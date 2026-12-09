// scanner.go: the scan queue and its four phases (discover, index, probe, thumbnails), progress, ETA and webhook.

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
)

// Phase weights (sum = 100) used for the overall percentage.
var phases = []struct {
	Name   string
	Label  string
	Weight float64
}{
	{"discover", "Discover files", 5},
	{"index", "Read folders & .info", 25},
	{"probe", "Probe videos", 20},
	{"thumbs", "Thumbnails", 50},
}

type ScanStep struct {
	At      time.Time `json:"at"`
	Percent int       `json:"percent"`
	Seconds float64   `json:"seconds"`
}

type ScanStatus struct {
	State       string     `json:"state"` // idle | scanning | finished | failed | cancelled
	Library     string     `json:"library"`
	LibraryName string     `json:"library_name"`
	Phase       string     `json:"phase"`
	PhaseLabel  string     `json:"phase_label"`
	PhaseIndex  int        `json:"phase_index"`
	Percent     float64    `json:"percent"`
	FilesDone   int64      `json:"files_done"`
	FilesTotal  int64      `json:"files_total"`
	EtaSeconds  *int64     `json:"eta_seconds"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	New         int64      `json:"new"`
	Changed     int64      `json:"changed"`
	Removed     int64      `json:"removed"`
	Error       string     `json:"error,omitempty"`
	Queue       []string   `json:"queue"`
	LastSteps   []ScanStep `json:"last_steps"`
}

type Scanner struct {
	cfg  *Config
	db   *sql.DB
	libs *LibStore

	mu       sync.Mutex
	status   ScanStatus
	queue    []string
	running  bool
	cancel   context.CancelFunc
	lastPct  int
	lastStep time.Time

	newCount, changedCount atomic.Int64
	discovered             atomic.Int64
	done, total            atomic.Int64
	phaseIdx               int

	// waitFor reports a library a Tools task is changing; its scan waits until the task ends.
	waitFor func(libID int) bool
}

func NewScanner(cfg *Config, db *sql.DB, libs *LibStore) *Scanner {
	return &Scanner{cfg: cfg, db: db, libs: libs, status: ScanStatus{State: "idle", Queue: []string{}, LastSteps: []ScanStep{}}}
}

func (s *Scanner) library(slug string) *Library { return s.libs.BySlug(slug) }

// Busy reports whether the library is being scanned or is queued.
func (s *Scanner) Busy(slug string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running && s.status.Library == slug && s.status.State == "scanning" {
		return true
	}
	for _, q := range s.queue {
		if q == slug {
			return true
		}
	}
	return false
}

func (s *Scanner) Status() ScanStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	st.Queue = append([]string{}, s.queue...)
	st.LastSteps = append([]ScanStep{}, s.status.LastSteps...)
	if s.running {
		st.FilesDone = s.done.Load()
		st.FilesTotal = s.total.Load()
	}
	return st
}

// Enqueue starts (or queues) a scan of the given library.
func (s *Scanner) Enqueue(slug string) error {
	if l := s.library(slug); l == nil {
		return fmt.Errorf("unknown library %q", slug)
	} else if !l.Enabled {
		return fmt.Errorf("library %q is disabled", l.Name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running && s.status.Library == slug {
		return nil
	}
	for _, q := range s.queue {
		if q == slug {
			return nil
		}
	}
	s.queue = append(s.queue, slug)
	if !s.running {
		s.running = true
		go s.loop()
	}
	return nil
}

func (s *Scanner) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = nil
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Scanner) loop() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.running = false
			s.mu.Unlock()
			return
		}
		slug := s.queue[0]
		s.queue = s.queue[1:]
		lib := s.library(slug)
		if lib == nil || !lib.Enabled {
			s.mu.Unlock()
			continue
		}
		if s.waitFor != nil && s.waitFor(lib.ID) {
			s.queue = append(s.queue, slug) // try again after the task
			s.mu.Unlock()
			time.Sleep(5 * time.Second)
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		now := time.Now()
		s.status = ScanStatus{State: "scanning", Library: slug, LibraryName: lib.Name, StartedAt: &now, LastSteps: []ScanStep{}, Queue: []string{}}
		s.lastPct, s.lastStep = 0, now
		s.phaseIdx = 0
		s.done.Store(0)
		s.total.Store(0)
		s.newCount.Store(0)
		s.changedCount.Store(0)
		s.discovered.Store(0)
		s.mu.Unlock()

		s.webhook("scan.started")
		removed, err := s.scan(ctx, lib)
		cancel()

		s.mu.Lock()
		fin := time.Now()
		s.status.FinishedAt = &fin
		s.status.EtaSeconds = nil
		s.status.New = s.newCount.Load()
		s.status.Changed = s.changedCount.Load()
		s.status.Removed = removed
		s.status.FilesDone, s.status.FilesTotal = s.done.Load(), s.total.Load()
		event := "scan.finished"
		switch {
		case errors.Is(err, context.Canceled):
			s.status.State = "cancelled"
			event = "scan.cancelled"
		case err != nil:
			s.status.State = "failed"
			s.status.Error = err.Error()
			event = "scan.failed"
		default:
			s.status.State = "finished"
			s.status.Percent = 100
			s.status.FilesDone, s.status.FilesTotal = s.discovered.Load(), s.discovered.Load()
		}
		s.cancel = nil
		s.mu.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("scan %s failed: %v", slug, err)
		} else {
			log.Printf("scan %s: %s (new %d, changed %d, removed %d)", slug, event, s.status.New, s.status.Changed, removed)
		}
		s.webhook(event)
	}
}

func (s *Scanner) setPhase(i int, total int64) {
	s.mu.Lock()
	s.phaseIdx = i
	s.status.Phase = phases[i].Name
	s.status.PhaseLabel = phases[i].Label
	s.status.PhaseIndex = i
	s.mu.Unlock()
	s.done.Store(0)
	s.total.Store(total)
	s.report()
}

func (s *Scanner) add(n int64) {
	s.done.Add(n)
	s.report()
}

// report recomputes the overall percentage and, on each whole-percent change,
// records a step and recomputes the ETA from the last 5 steps.
func (s *Scanner) report() {
	done, total := s.done.Load(), s.total.Load()
	s.mu.Lock()
	base := 0.0
	for i := 0; i < s.phaseIdx; i++ {
		base += phases[i].Weight
	}
	frac := 1.0
	if total > 0 {
		frac = math.Min(1, float64(done)/float64(total))
	}
	pct := base + phases[s.phaseIdx].Weight*frac
	s.status.Percent = math.Round(pct*10) / 10
	whole := int(pct)
	fire := false
	if whole > s.lastPct {
		now := time.Now()
		per := now.Sub(s.lastStep).Seconds() / float64(whole-s.lastPct)
		for p := s.lastPct + 1; p <= whole; p++ {
			s.status.LastSteps = append(s.status.LastSteps, ScanStep{At: now, Percent: p, Seconds: math.Round(per*10) / 10})
		}
		if len(s.status.LastSteps) > 5 {
			s.status.LastSteps = s.status.LastSteps[len(s.status.LastSteps)-5:]
		}
		sum := 0.0
		for _, st := range s.status.LastSteps {
			sum += st.Seconds
		}
		avg := sum / float64(len(s.status.LastSteps))
		eta := int64(avg * (100 - pct))
		s.status.EtaSeconds = &eta
		s.lastPct, s.lastStep = whole, now
		fire = true
	}
	s.mu.Unlock()
	if fire {
		go s.webhook("scan.progress")
	}
}

var webhookClient = &http.Client{Timeout: 5 * time.Second}

func (s *Scanner) webhook(event string) {
	if s.cfg.WebhookURL == "" {
		return
	}
	st := s.Status()
	body, _ := json.Marshal(map[string]any{"event": event, "status": st})
	req, err := http.NewRequest(http.MethodPost, s.cfg.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := webhookClient.Do(req)
	if err != nil {
		log.Printf("webhook %s: %v", event, err)
		return
	}
	resp.Body.Close()
}

func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || name == "#recycle" || name == "lost+found"
}

func (s *Scanner) scan(ctx context.Context, lib *Library) (int64, error) {
	if len(lib.Paths) == 0 {
		return 0, fmt.Errorf("library has no folders")
	}
	// Safety: never index (and later remove) a library whose folder is missing,
	// e.g. an unmounted disk — that would wipe favorites and playlists.
	for _, p := range lib.Paths {
		st, err := os.Stat(p.Path)
		if err != nil || !st.IsDir() {
			return 0, fmt.Errorf("folder %s is missing or not readable (is the disk mounted?)", p.Path)
		}
		if ents, err := os.ReadDir(p.Path); err != nil || len(ents) == 0 {
			var known int
			s.db.QueryRowContext(ctx, `SELECT count(*) FROM media WHERE path_id=$1`, p.ID).Scan(&known)
			if known > 0 {
				return 0, fmt.Errorf("folder %s is empty but %d items were indexed: refusing to remove them (is the disk mounted?)", p.Path, known)
			}
		}
	}
	var scanID int64
	if err := s.db.QueryRowContext(ctx, `UPDATE libraries SET last_scan_id = last_scan_id + 1, last_scan_started = now() WHERE id=$1 RETURNING last_scan_id`, lib.ID).Scan(&scanID); err != nil {
		return 0, err
	}
	s.libs.Load(ctx)

	// 1. Discover: count media files so progress has a denominator.
	s.setPhase(0, 0)
	var count int64
	skipped := map[string]bool{}
	for _, lp := range lib.Paths {
		root := lp.Path
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.IsDir() {
				if p != root && skipDir(d.Name()) {
					return filepath.SkipDir
				}
				if skipped[strings.ToLower(p)] {
					return filepath.SkipDir
				}
				if fi, err := readFolderInfo(filepath.Join(p, ".info")); err == nil {
					if fi.Skip && p != root {
						return filepath.SkipDir
					}
					for name := range fi.skipSet() {
						skipped[strings.ToLower(filepath.Join(p, name))] = true
					}
				}
				return nil
			}
			if mediaKind(d.Name()) != "" {
				count++
				if count%5000 == 0 {
					s.mu.Lock()
					s.status.FilesTotal = count
					s.mu.Unlock()
				}
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	s.discovered.Store(count)
	s.add(0)

	// 2. Index folders and files. All folders of a library are merged at its root.
	s.setPhase(1, count)
	rootID, err := s.ensureRoot(ctx, lib, scanID)
	if err != nil {
		return 0, err
	}
	for _, lp := range lib.Paths {
		if _, err := s.indexDir(ctx, lib, lp, "", &rootID, rootID, scanID, true); err != nil {
			return 0, err
		}
	}

	// Remove what disappeared from disk.
	removed, err := s.removeStale(ctx, lib, scanID)
	if err != nil {
		return 0, err
	}
	// Album counts right away, so empty folders stay hidden and real albums
	// show up while thumbnails are still being made.
	if err := s.finalizeFolders(ctx, lib); err != nil {
		return removed, err
	}

	// 3. Probe new/changed videos.
	if err := s.probePending(ctx, lib, 0); err != nil {
		return removed, err
	}

	// 4. Thumbnails.
	if err := s.thumbPending(ctx, lib, 0); err != nil {
		return removed, err
	}

	if err := s.finalizeFolders(ctx, lib); err != nil {
		return removed, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE libraries SET last_scan_at = now() WHERE id=$1`, lib.ID)
	s.libs.Load(ctx)
	return removed, err
}

type existingMedia struct {
	id          int64
	size, mtime int64
}

// ensureRoot creates/refreshes the library's root folder (path_id 0, rel ”).
func (s *Scanner) ensureRoot(ctx context.Context, lib *Library, scanID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO folders (library_id, path_id, parent_id, rel_path, name, sort_name, seen_scan)
		VALUES ($1, 0, NULL, '', $2, $3, $4)
		ON CONFLICT (library_id, path_id, rel_path) DO UPDATE SET name=EXCLUDED.name, sort_name=EXCLUDED.sort_name,
		  title='', year=NULL, location='', tags='{}', description='', cover_override='', seen_scan=EXCLUDED.seen_scan
		RETURNING id`, lib.ID, lib.Name, strings.ToLower(lib.Name), scanID).Scan(&id)
	return id, err
}

// indexDir upserts one folder, its files and (optionally) its sub-folders.
// rel == "" means the top of one of the library's folders: its content goes
// straight into the library root folder (rootID).
func (s *Scanner) indexDir(ctx context.Context, lib *Library, lp LibPath, rel string, parentID *int64, rootID, scanID int64, recursive bool) (int64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	abs := filepath.Join(lp.Path, filepath.FromSlash(rel))
	entries, err := os.ReadDir(abs)
	if err != nil {
		log.Printf("read dir %s: %v", abs, err)
		return 0, nil
	}

	info := &FolderInfo{Tags: []string{}}
	hasInfo := false
	if fi, err := readFolderInfo(filepath.Join(abs, ".info")); err == nil {
		info, hasInfo = fi, true
	}
	if info.Skip && rel != "" {
		// skip: true — leave it out; anything indexed earlier is removed as stale.
		return 0, nil
	}
	skipNames := info.skipSet()
	var year any
	if info.Year > 0 {
		year = info.Year
	}

	var folderID int64
	if rel == "" {
		folderID = rootID
		if hasInfo {
			s.db.ExecContext(ctx, `UPDATE folders SET title=$2, year=$3, location=$4, tags=$5, description=$6, cover_override=$7 WHERE id=$1`,
				rootID, info.Title, year, info.Location, pq.Array(info.Tags), info.Description, info.Cover)
		}
	} else {
		name := path.Base(rel)
		err = s.db.QueryRowContext(ctx, `
			INSERT INTO folders (library_id, path_id, parent_id, rel_path, name, sort_name, title, year, location, tags, description, cover_override, seen_scan)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (library_id, path_id, rel_path) DO UPDATE SET parent_id=EXCLUDED.parent_id, name=EXCLUDED.name, sort_name=EXCLUDED.sort_name,
			  title=EXCLUDED.title, year=EXCLUDED.year, location=EXCLUDED.location, tags=EXCLUDED.tags, description=EXCLUDED.description,
			  cover_override=EXCLUDED.cover_override, seen_scan=EXCLUDED.seen_scan
			RETURNING id`,
			lib.ID, lp.ID, parentID, rel, name, strings.ToLower(name), info.Title, year, info.Location, pq.Array(info.Tags), info.Description, info.Cover, scanID,
		).Scan(&folderID)
		if err != nil {
			return 0, fmt.Errorf("folder %s: %w", rel, err)
		}
	}

	existing := map[string]existingMedia{}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, size, mtime FROM media WHERE folder_id=$1 AND path_id=$2`, folderID, lp.ID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var e existingMedia
		var n string
		if err := rows.Scan(&e.id, &n, &e.size, &e.mtime); err != nil {
			rows.Close()
			return 0, err
		}
		existing[n] = e
	}
	rows.Close()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO media (library_id, path_id, folder_id, rel_path, name, sort_name, kind, size, mtime, probed, thumb_state, seen_scan)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,0,$11)
		ON CONFLICT (library_id, path_id, rel_path) DO UPDATE SET folder_id=EXCLUDED.folder_id, size=EXCLUDED.size, mtime=EXCLUDED.mtime,
		  kind=EXCLUDED.kind, probed=EXCLUDED.probed, thumb_state=0, seen_scan=EXCLUDED.seen_scan`)
	if err != nil {
		return 0, err
	}
	var unchanged []int64
	var files int64
	var subdirs []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() {
			if !skipDir(n) && !skipNames[strings.ToLower(n)] {
				subdirs = append(subdirs, n)
			}
			continue
		}
		kind := mediaKind(n)
		if kind == "" || strings.HasPrefix(n, "._") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		files++
		size, mtime := fi.Size(), fi.ModTime().Unix()
		if ex, ok := existing[n]; ok && ex.size == size && ex.mtime == mtime {
			unchanged = append(unchanged, ex.id)
			continue
		}
		if _, ok := existing[n]; ok {
			s.changedCount.Add(1)
		} else {
			s.newCount.Add(1)
		}
		frel := path.Join(rel, n)
		if _, err := upsert.ExecContext(ctx, lib.ID, lp.ID, folderID, frel, n, strings.ToLower(n), kind, size, mtime, kind != "video", scanID); err != nil {
			return 0, fmt.Errorf("media %s: %w", frel, err)
		}
	}
	if len(unchanged) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE media SET seen_scan=$1 WHERE id = ANY($2)`, scanID, pq.Array(unchanged)); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.add(files)

	if recursive {
		for _, sd := range subdirs {
			if _, err := s.indexDir(ctx, lib, lp, path.Join(rel, sd), &folderID, rootID, scanID, true); err != nil {
				return folderID, err
			}
		}
	}
	return folderID, nil
}

func (s *Scanner) removeStale(ctx context.Context, lib *Library, scanID int64) (int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM media WHERE library_id=$1 AND seen_scan<>$2`, lib.ID, scanID)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		removeThumb(s.cfg.DataDir, id)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM media WHERE library_id=$1 AND seen_scan<>$2`, lib.ID, scanID); err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM folders WHERE library_id=$1 AND seen_scan<>$2`, lib.ID, scanID); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

type pendingItem struct {
	id       int64
	pathID   int64
	rel      string
	kind     string
	duration float64
}

// probePending runs ffprobe on videos not probed yet. folderID>0 limits to one folder.
func (s *Scanner) probePending(ctx context.Context, lib *Library, folderID int64) error {
	where := `library_id=$1 AND kind='video' AND probed=FALSE`
	args := []any{lib.ID}
	if folderID > 0 {
		where += ` AND folder_id=$2`
		args = append(args, folderID)
	}
	var total int64
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM media WHERE `+where, args...).Scan(&total)
	if folderID == 0 {
		s.setPhase(2, total)
	}
	return s.processPending(ctx, lib, where, args, s.cfg.ProbeWorkers, folderID == 0, func(it pendingItem) {
		abs := filepath.Join(lib.Root(it.pathID), filepath.FromSlash(it.rel))
		r, err := probeVideo(ctx, s.cfg.FFprobe, abs)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("probe %s: unreadable or damaged video", it.rel)
				s.db.Exec(`UPDATE media SET probed=TRUE WHERE id=$1`, it.id)
			}
			return
		}
		s.db.Exec(`UPDATE media SET probed=TRUE, width=$2, height=$3, duration=$4, vcodec=$5, acodec=$6, bitrate=$7, quality=$8 WHERE id=$1`,
			it.id, r.Width, r.Height, r.Duration, r.VCodec, r.ACodec, r.Bitrate, qualityClass(r.Width, r.Height))
	})
}

func (s *Scanner) thumbPending(ctx context.Context, lib *Library, folderID int64) error {
	where := `library_id=$1 AND thumb_state=0`
	args := []any{lib.ID}
	if folderID > 0 {
		where += ` AND folder_id=$2`
		args = append(args, folderID)
	}
	var total int64
	s.db.QueryRowContext(ctx, `SELECT count(*) FROM media WHERE `+where, args...).Scan(&total)
	if folderID == 0 {
		s.setPhase(3, total)
	}
	return s.processPending(ctx, lib, where, args, s.cfg.ThumbWorkers, folderID == 0, func(it pendingItem) {
		abs := filepath.Join(lib.Root(it.pathID), filepath.FromSlash(it.rel))
		dst := thumbPath(s.cfg.DataDir, it.id)
		var err error
		if it.kind == "video" {
			err = makeVideoThumb(ctx, s.cfg.FFmpeg, abs, dst, it.duration)
		} else {
			err = makePhotoThumb(ctx, s.cfg.FFmpeg, abs, dst)
		}
		if ctx.Err() != nil {
			return
		}
		state := 1
		if err != nil {
			log.Printf("thumb %s: %v", it.rel, err)
			state = 2
		}
		s.db.Exec(`UPDATE media SET thumb_state=$2 WHERE id=$1`, it.id, state)
	})
}

// processPending pages through matching rows by id and fans out to workers.
func (s *Scanner) processPending(ctx context.Context, lib *Library, where string, args []any, workers int, track bool, fn func(pendingItem)) error {
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan pendingItem, workers*4)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if ctx.Err() == nil {
					fn(it)
				}
				if track {
					s.add(1)
				}
			}
		}()
	}
	var last int64
	var err error
	n := len(args)
	for ctx.Err() == nil {
		q := fmt.Sprintf(`SELECT id, path_id, rel_path, kind, duration FROM media WHERE %s AND id > $%d ORDER BY id LIMIT 500`, where, n+1)
		rows, qerr := s.db.QueryContext(ctx, q, append(append([]any{}, args...), last)...)
		if qerr != nil {
			err = qerr
			break
		}
		var batch []pendingItem
		for rows.Next() {
			var it pendingItem
			rows.Scan(&it.id, &it.pathID, &it.rel, &it.kind, &it.duration)
			batch = append(batch, it)
		}
		rows.Close()
		if len(batch) == 0 {
			break
		}
		for _, it := range batch {
			select {
			case jobs <- it:
			case <-ctx.Done():
			}
			last = it.id
		}
	}
	close(jobs)
	wg.Wait()
	if err == nil {
		err = ctx.Err()
	}
	return err
}

// finalizeFolders computes item counts and picks covers.
func (s *Scanner) finalizeFolders(ctx context.Context, lib *Library) error {
	stmts := []string{
		// direct counts
		`UPDATE folders f SET direct_count = COALESCE(c.n,0) FROM (
			SELECT fo.id, (SELECT count(*) FROM media m WHERE m.folder_id = fo.id AND m.thumb_state <> 2) AS n FROM folders fo WHERE fo.library_id=$1
		) c WHERE f.id = c.id`,
		// drop covers that no longer exist
		`UPDATE folders f SET cover_media_id = NULL WHERE library_id=$1 AND cover_media_id IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM media m WHERE m.id = f.cover_media_id AND m.thumb_state = 1)`,
		// .info cover override
		`UPDATE folders f SET cover_media_id = m.id FROM media m
		  WHERE f.library_id=$1 AND f.cover_override <> '' AND m.folder_id = f.id AND m.name = f.cover_override AND m.thumb_state = 1`,
		// random photo in the folder itself
		`UPDATE folders f SET cover_media_id = (
			SELECT m.id FROM media m WHERE m.folder_id = f.id AND m.kind='photo' AND m.thumb_state=1 ORDER BY random() LIMIT 1)
		  WHERE f.library_id=$1 AND f.cover_media_id IS NULL`,
		// else a video frame
		`UPDATE folders f SET cover_media_id = (
			SELECT m.id FROM media m WHERE m.folder_id = f.id AND m.thumb_state=1 ORDER BY random() LIMIT 1)
		  WHERE f.library_id=$1 AND f.cover_media_id IS NULL`,
	}
	for _, q := range stmts {
		if _, err := s.db.ExecContext(ctx, q, lib.ID); err != nil {
			return err
		}
	}

	// Bottom-up pass for totals and covers of folders that only hold sub-folders.
	type node struct {
		id, parent int64
		hasParent  bool
		direct     int
		total      int
		photos     int
		videos     int
		cover      sql.NullInt64
		children   []*node
	}
	rows, err := s.db.QueryContext(ctx, `SELECT f.id, f.parent_id, f.direct_count, f.cover_media_id, COALESCE(c.p, 0), COALESCE(c.v, 0)
		FROM folders f LEFT JOIN (
			SELECT folder_id, count(*) FILTER (WHERE kind='photo') AS p, count(*) FILTER (WHERE kind='video') AS v
			FROM media WHERE library_id=$1 AND thumb_state <> 2 GROUP BY folder_id
		) c ON c.folder_id = f.id
		WHERE f.library_id=$1`, lib.ID)
	if err != nil {
		return err
	}
	nodes := map[int64]*node{}
	for rows.Next() {
		n := &node{}
		var parent sql.NullInt64
		rows.Scan(&n.id, &parent, &n.direct, &n.cover, &n.photos, &n.videos)
		n.parent, n.hasParent = parent.Int64, parent.Valid
		nodes[n.id] = n
	}
	rows.Close()
	var roots []*node
	for _, n := range nodes {
		if p, ok := nodes[n.parent]; n.hasParent && ok {
			p.children = append(p.children, n)
		} else {
			roots = append(roots, n)
		}
	}
	var walk func(n *node)
	walk = func(n *node) {
		n.total = n.direct
		var childCovers []int64
		for _, c := range n.children {
			walk(c)
			n.total += c.total
			n.photos += c.photos
			n.videos += c.videos
			if c.cover.Valid {
				childCovers = append(childCovers, c.cover.Int64)
			}
		}
		if !n.cover.Valid && len(childCovers) > 0 {
			n.cover = sql.NullInt64{Int64: childCovers[rand.Intn(len(childCovers))], Valid: true}
		}
	}
	for _, r := range roots {
		walk(r)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(ctx, `UPDATE folders SET total_count=$2, cover_media_id=$3, total_photos=$4, total_videos=$5 WHERE id=$1`)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		var cover any
		if n.cover.Valid {
			cover = n.cover.Int64
		}
		if _, err := st.ExecContext(ctx, n.id, n.total, cover, n.photos, n.videos); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RefreshFolder re-indexes a single folder (used after restoring from trash).
// RefreshTree indexes a folder and everything below it (an album restored from the Bin).
func (s *Scanner) RefreshTree(lib *Library, pathID int64, rel string) error {
	ctx := context.Background()
	var lp LibPath
	for _, p := range lib.Paths {
		if p.ID == pathID {
			lp = p
		}
	}
	var rootID int64
	if lp.ID == 0 || s.db.QueryRow(`SELECT id FROM folders WHERE library_id=$1 AND path_id=0 AND rel_path=''`, lib.ID).Scan(&rootID) != nil {
		return s.Enqueue(lib.Slug)
	}
	parentID := rootID
	if dir := path.Dir(rel); dir != "." && dir != "" {
		if s.db.QueryRow(`SELECT id FROM folders WHERE library_id=$1 AND path_id=$2 AND rel_path=$3`, lib.ID, pathID, dir).Scan(&parentID) != nil {
			return s.Enqueue(lib.Slug) // its parent album is gone too: a full scan rebuilds the tree
		}
	}
	var scanID int64
	s.db.QueryRow(`SELECT last_scan_id FROM libraries WHERE id=$1`, lib.ID).Scan(&scanID)
	if _, err := s.indexDir(ctx, lib, lp, rel, &parentID, rootID, scanID, true); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM folders WHERE library_id=$1 AND path_id=$2 AND (rel_path=$3 OR left(rel_path, length($3)+1) = $3 || '/')`, lib.ID, pathID, rel)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.probePending(ctx, lib, id); err != nil {
			return err
		}
		if err := s.thumbPending(ctx, lib, id); err != nil {
			return err
		}
	}
	return s.finalizeFolders(ctx, lib)
}

func (s *Scanner) RefreshFolder(lib *Library, pathID int64, rel string) error {
	ctx := context.Background()
	var rootID int64
	if err := s.db.QueryRow(`SELECT id FROM folders WHERE library_id=$1 AND path_id=0 AND rel_path=''`, lib.ID).Scan(&rootID); err != nil {
		return s.Enqueue(lib.Slug)
	}
	var lp LibPath
	for _, p := range lib.Paths {
		if p.ID == pathID {
			lp = p
		}
	}
	if lp.ID == 0 {
		return nil
	}
	folderID := rootID
	var parent sql.NullInt64
	if rel != "" {
		if err := s.db.QueryRow(`SELECT id, parent_id FROM folders WHERE library_id=$1 AND path_id=$2 AND rel_path=$3`, lib.ID, pathID, rel).Scan(&folderID, &parent); err != nil {
			return s.Enqueue(lib.Slug)
		}
	}
	var scanID int64
	s.db.QueryRow(`SELECT last_scan_id FROM libraries WHERE id=$1`, lib.ID).Scan(&scanID)
	pp := &rootID
	if parent.Valid {
		pp = &parent.Int64
	}
	if _, err := s.indexDir(ctx, lib, lp, rel, pp, rootID, scanID, false); err != nil {
		return err
	}
	if err := s.probePending(ctx, lib, folderID); err != nil {
		return err
	}
	if err := s.thumbPending(ctx, lib, folderID); err != nil {
		return err
	}
	return s.finalizeFolders(ctx, lib)
}
