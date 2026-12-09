// metrics.go: response-time tracking, the System page data and the disk speed test.

package main

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ---------- request timing ----------

type sample struct {
	at  time.Time
	ms  float64
	err bool
}

type ring struct {
	mu    sync.Mutex
	buf   []sample
	next  int
	full  bool
	total int64
	errs  int64
}

func newRing(n int) *ring { return &ring{buf: make([]sample, n)} }

func (r *ring) add(ms float64, err bool) {
	r.mu.Lock()
	r.buf[r.next] = sample{time.Now(), ms, err}
	r.next = (r.next + 1) % len(r.buf)
	if r.next == 0 {
		r.full = true
	}
	r.total++
	if err {
		r.errs++
	}
	r.mu.Unlock()
}

type timingStats struct {
	Count     int64   `json:"count"`
	Errors    int64   `json:"errors"`
	PerMinute int     `json:"per_minute"`
	Window    int     `json:"window"`
	AvgMs     float64 `json:"avg_ms"`
	P50Ms     float64 `json:"p50_ms"`
	P95Ms     float64 `json:"p95_ms"`
	MaxMs     float64 `json:"max_ms"`
}

// stats over the last 15 minutes of the buffer.
func (r *ring) stats() timingStats {
	r.mu.Lock()
	n := r.next
	if r.full {
		n = len(r.buf)
	}
	cut := time.Now().Add(-15 * time.Minute)
	min := time.Now().Add(-time.Minute)
	var vals []float64
	perMin := 0
	for i := 0; i < n; i++ {
		s := r.buf[i]
		if s.at.Before(cut) {
			continue
		}
		vals = append(vals, s.ms)
		if s.at.After(min) {
			perMin++
		}
	}
	st := timingStats{Count: r.total, Errors: r.errs, PerMinute: perMin, Window: len(vals)}
	r.mu.Unlock()
	if len(vals) == 0 {
		return st
	}
	sort.Float64s(vals)
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	round := func(f float64) float64 { return float64(int(f*10+0.5)) / 10 }
	st.AvgMs = round(sum / float64(len(vals)))
	st.P50Ms = round(vals[len(vals)/2])
	st.P95Ms = round(vals[int(float64(len(vals)-1)*0.95)])
	st.MaxMs = round(vals[len(vals)-1])
	return st
}

type Metrics struct {
	start  time.Time
	api    *ring
	thumbs *ring
	media  *ring // time to first byte isn't measured; only counts + errors matter here
	dbPing *ring
}

func newMetrics() *Metrics {
	return &Metrics{start: time.Now(), api: newRing(4000), thumbs: newRing(4000), media: newRing(1000), dbPing: newRing(500)}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (m *Metrics) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		sw := &statusWriter{ResponseWriter: w, code: 200}
		t0 := time.Now()
		next.ServeHTTP(sw, r)
		ms := float64(time.Since(t0).Microseconds()) / 1000
		bad := sw.code >= 500
		switch {
		case strings.HasSuffix(p, "/thumb"):
			m.thumbs.add(ms, bad)
		case strings.Contains(p, "/original") || strings.Contains(p, "/stream") || strings.Contains(p, "/hls/"):
			m.media.add(ms, bad)
		case p == "/api/v1/admin/system" || p == "/api/v1/scan/status":
			// polled constantly by the UI: keep them out of the averages
		default:
			m.api.add(ms, bad)
		}
	})
}

// dbPingLoop measures a trivial round trip to PostgreSQL every 30 s.
func (a *App) dbPingLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		t0 := time.Now()
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		var one int
		err := a.db.QueryRowContext(c, `SELECT 1`).Scan(&one)
		cancel()
		a.metrics.dbPing.add(float64(time.Since(t0).Microseconds())/1000, err != nil)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---------- disk usage ----------

type diskInfo struct {
	Path      string  `json:"path"`
	Label     string  `json:"label"`
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Free      uint64  `json:"free"`
	UsedPct   float64 `json:"used_pct"`
	ReadMBs   float64 `json:"read_mb_s,omitempty"`
	OK        bool    `json:"ok"`
	ReadError string  `json:"read_error,omitempty"`
}

func statDisk(path, label string) diskInfo {
	d := diskInfo{Path: path, Label: label}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return d
	}
	d.OK = true
	d.Total = st.Blocks * uint64(st.Bsize)
	d.Free = st.Bavail * uint64(st.Bsize)
	d.Used = d.Total - st.Bfree*uint64(st.Bsize)
	if d.Total > 0 {
		d.UsedPct = float64(int(float64(d.Used)/float64(d.Total)*1000)) / 10
	}
	return d
}

// cached thumbnail folder size (walking millions of files is slow).
type dirSize struct {
	mu      sync.Mutex
	bytes   int64
	files   int64
	at      time.Time
	running bool
}

func (d *dirSize) get(path string) (int64, int64, time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.running && time.Since(d.at) > 10*time.Minute {
		d.running = true
		go func() {
			var b, n int64
			filepath.WalkDir(path, func(p string, e fs.DirEntry, err error) error {
				if err == nil && !e.IsDir() {
					if fi, err := e.Info(); err == nil {
						b += fi.Size()
						n++
					}
				}
				return nil
			})
			d.mu.Lock()
			d.bytes, d.files, d.at, d.running = b, n, time.Now(), false
			d.mu.Unlock()
		}()
	}
	return d.bytes, d.files, d.at
}

func readFirstLine(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
}

func cgroupMemory() (used, limit int64) {
	if v := readFirstLine("/sys/fs/cgroup/memory.current"); v != "" {
		used, _ = strconv.ParseInt(v, 10, 64)
		if l := readFirstLine("/sys/fs/cgroup/memory.max"); l != "" && l != "max" {
			limit, _ = strconv.ParseInt(l, 10, 64)
		}
		return
	}
	if v := readFirstLine("/sys/fs/cgroup/memory/memory.usage_in_bytes"); v != "" {
		used, _ = strconv.ParseInt(v, 10, 64)
		limit, _ = strconv.ParseInt(readFirstLine("/sys/fs/cgroup/memory/memory.limit_in_bytes"), 10, 64)
		if limit > 1<<50 {
			limit = 0
		}
	}
	return
}

// ---------- endpoint ----------

// GET /api/v1/admin/system
func (a *App) handleSystem(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	out := map[string]any{"version": version, "uptime_s": int64(time.Since(a.metrics.start).Seconds())}

	// Database
	dbm := map[string]any{}
	t0 := time.Now()
	var one int
	if err := a.db.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err == nil {
		dbm["ping_ms"] = float64(time.Since(t0).Microseconds()) / 1000
	}
	var dbSize int64
	var pgVersion string
	a.db.QueryRowContext(ctx, `SELECT pg_database_size(current_database()), current_setting('server_version')`).Scan(&dbSize, &pgVersion)
	dbm["size"] = dbSize
	dbm["version"] = pgVersion
	var hit, read, conns, xacts int64
	a.db.QueryRowContext(ctx, `SELECT blks_hit, blks_read, numbackends, xact_commit FROM pg_stat_database WHERE datname = current_database()`).Scan(&hit, &read, &conns, &xacts)
	if hit+read > 0 {
		dbm["cache_hit_pct"] = float64(int(float64(hit)/float64(hit+read)*1000)) / 10
	}
	dbm["connections"] = conns
	dbm["transactions"] = xacts
	tables := []map[string]any{}
	rows, err := a.db.QueryContext(ctx, `SELECT c.relname, pg_total_relation_size(c.oid), COALESCE(s.n_live_tup, 0)
		FROM pg_class c LEFT JOIN pg_stat_user_tables s ON s.relid = c.oid
		WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace ORDER BY 2 DESC`)
	if err == nil {
		for rows.Next() {
			var n string
			var sz, live int64
			rows.Scan(&n, &sz, &live)
			tables = append(tables, map[string]any{"name": n, "size": sz, "rows": live})
		}
		rows.Close()
	}
	dbm["tables"] = tables
	dbm["ping"] = a.metrics.dbPing.stats()
	pool := a.db.Stats()
	dbm["pool_open"] = pool.OpenConnections
	dbm["pool_in_use"] = pool.InUse
	dbm["pool_wait_count"] = pool.WaitCount
	out["database"] = dbm

	// Index counts
	var photos, videos, folders, pendingThumbs, failedThumbs int64
	a.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE kind='photo'), count(*) FILTER (WHERE kind='video'),
		count(*) FILTER (WHERE thumb_state=0), count(*) FILTER (WHERE thumb_state=2) FROM media`).Scan(&photos, &videos, &pendingThumbs, &failedThumbs)
	a.db.QueryRowContext(ctx, `SELECT count(*) FROM folders`).Scan(&folders)
	out["index"] = map[string]any{"photos": photos, "videos": videos, "folders": folders, "thumbs_pending": pendingThumbs, "thumbs_failed": failedThumbs}

	// Response times
	out["requests"] = map[string]any{"api": a.metrics.api.stats(), "thumbs": a.metrics.thumbs.stats(), "media": a.metrics.media.stats()}

	// Disks
	disks := []diskInfo{statDisk(a.cfg.DataDir, "Data (thumbnails)")}
	if a.cfg.TranscodeDir != filepath.Join(a.cfg.DataDir, "transcode") {
		disks = append(disks, statDisk(a.cfg.TranscodeDir, "Transcode cache"))
	}
	seen := map[uint64]bool{}
	for _, root := range a.cfg.MediaRoots {
		d := statDisk(root, "Media "+root)
		key := d.Total ^ (d.Free << 1)
		if d.OK && seen[key] {
			continue
		}
		seen[key] = true
		disks = append(disks, d)
	}
	out["disks"] = disks
	tb, tn, tat := a.thumbSize.get(filepath.Join(a.cfg.DataDir, "thumbs"))
	thumbInfo := map[string]any{"bytes": tb, "files": tn, "size": thumbMax, "quality": thumbQuality, "format": thumbFormat}
	if !tat.IsZero() {
		thumbInfo["measured_at"] = tat
	}
	out["thumbnails"] = thumbInfo

	// Server
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	srv := map[string]any{"go_heap": ms.HeapAlloc, "go_sys": ms.Sys, "goroutines": runtime.NumGoroutine(), "cpus": runtime.NumCPU()}
	if la := readFirstLine("/proc/loadavg"); la != "" {
		f := strings.Fields(la)
		if len(f) >= 3 {
			srv["load"] = f[:3]
		}
	}
	if used, limit := cgroupMemory(); used > 0 {
		srv["container_mem"] = used
		if limit > 0 {
			srv["container_mem_limit"] = limit
		}
	}
	a.hls.mu.Lock()
	srv["transcodes"] = len(a.hls.sessions)
	paused := 0
	for _, s := range a.hls.sessions {
		if s.paused.Load() {
			paused++
		}
	}
	srv["transcodes_paused"] = paused
	a.hls.mu.Unlock()
	srv["max_transcodes"] = a.cfg.MaxTranscodes
	srv["hwaccel"] = a.cfg.HWAccel
	out["server"] = srv
	writeJSON(w, 200, out)
}

// POST /api/v1/admin/disktest: reads up to 64 MB from a few media files to measure read speed.
func (a *App) handleDiskTest(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	rows, err := a.db.QueryContext(ctx, `SELECT library_id, path_id, rel_path FROM media WHERE size > 4000000 ORDER BY random() LIMIT 8`)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	type f struct {
		lib    int
		pathID int64
		rel    string
	}
	var files []f
	for rows.Next() {
		var x f
		rows.Scan(&x.lib, &x.pathID, &x.rel)
		files = append(files, x)
	}
	rows.Close()
	if len(files) == 0 {
		jsonErr(w, 404, "no files larger than 4 MB to test with")
		return
	}
	buf := make([]byte, 1<<20)
	var total int64
	t0 := time.Now()
	for _, x := range files {
		lib := a.libs.ByID(x.lib)
		if lib == nil {
			continue
		}
		fh, err := os.Open(filepath.Join(lib.Root(x.pathID), filepath.FromSlash(x.rel)))
		if err != nil {
			continue
		}
		for i := 0; i < 8 && ctx.Err() == nil; i++ {
			n, err := fh.Read(buf)
			total += int64(n)
			if err != nil {
				break
			}
		}
		fh.Close()
	}
	secs := time.Since(t0).Seconds()
	mbs := 0.0
	if secs > 0 {
		mbs = float64(total) / 1e6 / secs
	}
	writeJSON(w, 200, map[string]any{"bytes": total, "seconds": float64(int(secs*1000)) / 1000, "mb_s": float64(int(mbs*10)) / 10, "files": len(files),
		"note": "Files the OS has cached recently read faster than the disk itself."})
}

// POST /api/v1/admin/rebuild-thumbs: delete all thumbnails and recreate them
// (e.g. after changing THUMB_SIZE). Covers are rebuilt on demand meanwhile.
func (a *App) handleRebuildThumbs(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(a.cfg.DataDir, "thumbs")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && e.Name() != "trash" {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	res, err := a.db.Exec(`UPDATE media SET thumb_state = 0`)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	n, _ := res.RowsAffected()
	for _, l := range a.libs.All() {
		if l.Enabled {
			a.scanner.Enqueue(l.Slug)
		}
	}
	a.thumbSize.mu.Lock()
	a.thumbSize.at = time.Time{}
	a.thumbSize.mu.Unlock()
	writeJSON(w, 200, map[string]any{"queued": n, "size": thumbMax, "quality": thumbQuality, "format": thumbFormat})
}
