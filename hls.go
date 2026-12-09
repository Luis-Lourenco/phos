// hls.go: HLS transcode sessions (start, pause/resume, segment pruning, idle reaper).

package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// HLS transcoding: ffmpeg writes 4-second segments to TRANSCODE_DIR/<sid>/
// (a RAM disk in docker-compose) while the browser plays them (Safari/iOS
// natively, others with hls.js). To keep memory bounded, ffmpeg is paused when
// it gets more than ~4 minutes ahead of the player and resumed when the player
// catches up, and segments more than ~2 minutes behind the player are deleted.
// Sessions stop after 5 minutes without requests or when the player asks.

const (
	segAhead  = 60 // segments (4 s each) ffmpeg may run ahead of the player
	segBehind = 30 // segments kept behind the player for short seeks back
)

type hlsSession struct {
	id         string
	mediaID    int64
	dir        string
	cancel     context.CancelFunc
	ready      chan struct{} // closed when the first segment exists (or on failure)
	done       chan struct{} // closed when ffmpeg exits
	failed     atomic.Bool
	lastAccess atomic.Int64
	lastSeg    atomic.Int64 // most recent segment the player asked for
	paused     atomic.Bool
}

func (s *hlsSession) touch() { s.lastAccess.Store(time.Now().UnixNano()) }

type hlsManager struct {
	app      *App
	mu       sync.Mutex
	sessions map[string]*hlsSession
	base     string
}

var (
	sidRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
	segRe = regexp.MustCompile(`^seg_\d{5,}\.ts$`)
)

func newHLSManager(a *App) *hlsManager {
	base := a.cfg.TranscodeDir
	if entries, err := os.ReadDir(base); err == nil {
		for _, e := range entries {
			os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
	os.MkdirAll(base, 0o755)
	m := &hlsManager{app: a, sessions: map[string]*hlsSession{}, base: base}
	go m.reaper()
	return m
}

func (m *hlsManager) reaper() {
	for range time.Tick(15 * time.Second) {
		cutoff := time.Now().Add(-5 * time.Minute).UnixNano()
		m.mu.Lock()
		var idle []string
		for id, s := range m.sessions {
			if s.lastAccess.Load() < cutoff {
				idle = append(idle, id)
			}
		}
		m.mu.Unlock()
		for _, id := range idle {
			m.stop(id)
		}
	}
}

func (m *hlsManager) stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.cancel()
	<-s.done
	os.RemoveAll(s.dir)
}

func (m *hlsManager) get(id string) *hlsSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// start launches ffmpeg for a new session (or returns the existing one).
func (m *hlsManager) start(id string, mediaID int64, src string, startAt float64, p qualityPreset) *hlsSession {
	m.mu.Lock()
	if s := m.sessions[id]; s != nil {
		m.mu.Unlock()
		return s
	}
	// Respect MAX_TRANSCODES: stop the least recently used sessions.
	var victims []string
	for len(m.sessions)-len(victims) >= m.app.cfg.MaxTranscodes {
		var oldest *hlsSession
		for vid, s := range m.sessions {
			skip := false
			for _, v := range victims {
				if v == vid {
					skip = true
				}
			}
			if !skip && (oldest == nil || s.lastAccess.Load() < oldest.lastAccess.Load()) {
				oldest = s
			}
		}
		if oldest == nil {
			break
		}
		victims = append(victims, oldest.id)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &hlsSession{id: id, mediaID: mediaID, dir: filepath.Join(m.base, id), cancel: cancel,
		ready: make(chan struct{}), done: make(chan struct{})}
	s.touch()
	m.sessions[id] = s
	m.mu.Unlock()
	for _, v := range victims {
		go m.stop(v)
	}
	go m.run(ctx, s, src, startAt, p)
	return s
}

func (m *hlsManager) run(ctx context.Context, s *hlsSession, src string, startAt float64, p qualityPreset) {
	defer close(s.done)
	readyOnce := sync.Once{}
	markReady := func() { readyOnce.Do(func() { close(s.ready) }) }
	defer markReady()

	modes := []string{m.app.cfg.HWAccel}
	if m.app.cfg.HWAccel != "none" {
		modes = append(modes, "none")
	}
	for i, mode := range modes {
		os.RemoveAll(s.dir)
		if err := os.MkdirAll(s.dir, 0o755); err != nil {
			log.Printf("hls: %v", err)
			s.failed.Store(true)
			return
		}
		args := m.app.ffmpegInputArgs(mode, src, startAt, p)
		args = append(args,
			"-f", "hls", "-hls_time", "4", "-hls_list_size", "0", "-hls_playlist_type", "event",
			"-hls_flags", "independent_segments+temp_file", "-start_number", "0",
			"-hls_segment_filename", filepath.Join(s.dir, "seg_%05d.ts"),
			filepath.Join(s.dir, "index.m3u8"))
		cmd := exec.CommandContext(ctx, m.app.cfg.FFmpeg, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			log.Printf("hls: ffmpeg start: %v", err)
			continue
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		throttleDone := make(chan struct{})
		go s.throttle(cmd.Process, throttleDone)

		gotSegment := false
		tick := time.NewTicker(150 * time.Millisecond)
	wait:
		for {
			select {
			case err := <-exited:
				tick.Stop()
				close(throttleDone)
				gotSegment = gotSegment || playlistHasSegment(s.dir)
				if gotSegment {
					markReady()
					if err != nil && ctx.Err() == nil {
						log.Printf("hls (%s) ended with error: %v %s", mode, err, firstLine(stderr.String()))
					}
					return
				}
				if ctx.Err() != nil {
					return
				}
				log.Printf("hls: transcode with %s failed: %s", mode, firstLine(stderr.String()))
				if i == len(modes)-1 {
					s.failed.Store(true)
					return
				}
				break wait // try the next mode
			case <-tick.C:
				if !gotSegment && playlistHasSegment(s.dir) {
					gotSegment = true
					markReady()
				}
			}
		}
	}
	s.failed.Store(true)
}

// throttle pauses/resumes ffmpeg and prunes old segments while it runs.
func (s *hlsSession) throttle(proc *os.Process, done chan struct{}) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		entries, err := os.ReadDir(s.dir)
		if err != nil {
			continue
		}
		newest := int64(-1)
		req := s.lastSeg.Load()
		for _, e := range entries {
			n := segIndex(e.Name())
			if n < 0 {
				continue
			}
			if n > newest {
				newest = n
			}
			if n < req-segBehind {
				os.Remove(filepath.Join(s.dir, e.Name()))
			}
		}
		ahead := newest - req
		if !s.paused.Load() && ahead > segAhead {
			if proc.Signal(syscall.SIGSTOP) == nil {
				s.paused.Store(true)
			}
		} else if s.paused.Load() && ahead < segAhead/2 {
			if proc.Signal(syscall.SIGCONT) == nil {
				s.paused.Store(false)
			}
		}
	}
}

func segIndex(name string) int64 {
	if !segRe.MatchString(name) {
		return -1
	}
	n, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(name, "seg_"), ".ts"), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func playlistHasSegment(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "index.m3u8"))
	return err == nil && bytes.Contains(b, []byte("#EXTINF"))
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// GET /api/v1/media/{id}/hls/{sid}/{file}
//
//	index.m3u8?q=3m&t=12.5  starts the session if needed and returns the playlist
//	seg_00000.ts            returns a segment (waits briefly if not written yet)
func (a *App) handleHLS(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	sid := r.PathValue("sid")
	file := r.PathValue("file")
	if !sidRe.MatchString(sid) {
		http.Error(w, "bad session", 400)
		return
	}
	m, lib, ok := a.loadMedia(r, id)
	if !ok || m.Kind != "video" {
		http.NotFound(w, r)
		return
	}
	a.serveHLS(w, r, id, sid, file, filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel)))
}

// serveHLS runs an HLS session for one file. key tells sessions apart (a media id, or a
// negative number for a file that is not in the library yet, like a joined video under review).
func (a *App) serveHLS(w http.ResponseWriter, r *http.Request, id int64, sid, file, abs string) {
	w.Header().Set("Cache-Control", "no-store")

	if file == "index.m3u8" {
		s := a.hls.get(sid)
		if s == nil {
			p, okp := presets[r.URL.Query().Get("q")]
			if !okp {
				p = presets["3m"]
			}
			start, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
			if start < 0 {
				start = 0
			}
			s = a.hls.start(sid, id, abs, start, p)
		}
		if s.mediaID != id {
			http.Error(w, "session belongs to another item", 409)
			return
		}
		s.touch()
		select {
		case <-s.ready:
		case <-time.After(30 * time.Second):
			http.Error(w, "transcoder is too slow to start", 504)
			return
		case <-r.Context().Done():
			return
		}
		if s.failed.Load() && !playlistHasSegment(s.dir) {
			http.Error(w, "transcode failed: see server logs", 500)
			return
		}
		b, err := os.ReadFile(filepath.Join(s.dir, "index.m3u8"))
		if err != nil {
			http.Error(w, "playlist not ready", 503)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Write(b)
		return
	}

	if !segRe.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	s := a.hls.get(sid)
	if s == nil {
		http.Error(w, "session expired", 410)
		return
	}
	s.touch()
	idx := segIndex(file)
	p := filepath.Join(s.dir, file)
	if _, err := os.Stat(p); err != nil && idx < s.lastSeg.Load()-segBehind {
		// Already dropped from the RAM cache: the player restarts the transcode here.
		http.Error(w, "segment gone", http.StatusGone)
		return
	}
	s.lastSeg.Store(idx)
	deadline := time.Now().Add(20 * time.Second)
	for {
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			break
		}
		select {
		case <-s.done:
			if _, err := os.Stat(p); err != nil {
				http.Error(w, "segment gone", http.StatusGone)
				return
			}
		case <-r.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			http.Error(w, "segment not ready", 503)
			return
		}
	}
	w.Header().Set("Content-Type", "video/mp2t")
	http.ServeFile(w, r, p)
}

// DELETE /api/v1/hls/{sid}: the player is done with this session.
func (a *App) handleHLSStop(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("sid")
	if sidRe.MatchString(sid) {
		go a.hls.stop(sid)
	}
	w.WriteHeader(204)
}
