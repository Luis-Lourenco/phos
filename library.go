// library.go: libraries and their folders, visibility (canSee), library CRUD, folder browser and scan schedule.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

type LibPath struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

// Library is one media library, managed from the Admin page and stored in PostgreSQL.
type Library struct {
	ID            int       `json:"id"`
	Slug          string    `json:"slug"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"` // albums | videos | photos
	Enabled       bool      `json:"enabled"`
	Paths         []LibPath `json:"paths"`
	Schedule      string    `json:"schedule"` // off | interval | daily
	IntervalHours int       `json:"interval_hours"`
	DailyHour     int       `json:"daily_hour"`
	Users         []string  `json:"users"` // empty = everyone
	LastScanAt    *time.Time
	LastStarted   *time.Time
}

func (l *Library) Root(pathID int64) string {
	for _, p := range l.Paths {
		if p.ID == pathID {
			return p.Path
		}
	}
	return ""
}

type LibStore struct {
	db   *sql.DB
	mu   sync.RWMutex
	libs []*Library
}

func (s *LibStore) Load(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, slug, name, kind, enabled, schedule, interval_hours, daily_hour, users, last_scan_at, last_scan_started
		FROM libraries ORDER BY lower(name)`)
	if err != nil {
		return err
	}
	var libs []*Library
	byID := map[int]*Library{}
	for rows.Next() {
		l := &Library{}
		var last, started sql.NullTime
		if err := rows.Scan(&l.ID, &l.Slug, &l.Name, &l.Kind, &l.Enabled, &l.Schedule, &l.IntervalHours, &l.DailyHour, pq.Array(&l.Users), &last, &started); err != nil {
			rows.Close()
			return err
		}
		if last.Valid {
			l.LastScanAt = &last.Time
		}
		if started.Valid {
			l.LastStarted = &started.Time
		}
		if l.Users == nil {
			l.Users = []string{}
		}
		l.Paths = []LibPath{}
		libs = append(libs, l)
		byID[l.ID] = l
	}
	rows.Close()
	prow, err := s.db.QueryContext(ctx, `SELECT id, library_id, path FROM library_paths ORDER BY library_id, position, id`)
	if err != nil {
		return err
	}
	for prow.Next() {
		var p LibPath
		var lid int
		prow.Scan(&p.ID, &lid, &p.Path)
		if l := byID[lid]; l != nil {
			l.Paths = append(l.Paths, p)
		}
	}
	prow.Close()
	s.mu.Lock()
	s.libs = libs
	s.mu.Unlock()
	return nil
}

func (s *LibStore) All() []*Library {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]*Library{}, s.libs...)
}

func (s *LibStore) ByID(id int) *Library {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, l := range s.libs {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func (s *LibStore) BySlug(slug string) *Library {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, l := range s.libs {
		if l.Slug == slug {
			return l
		}
	}
	return nil
}

// canSee: admins see every enabled library; others need the library to be
// visible to them (everyone or listed) and allowed by their USERS entry.
func canSee(u *User, l *Library) bool {
	if u == nil || l == nil || !l.Enabled {
		return false
	}
	if u.Admin {
		return true
	}
	if len(l.Users) > 0 {
		found := false
		for _, n := range l.Users {
			if strings.EqualFold(n, u.Name) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return u.All || u.Libs[l.Slug]
}

// ---------- path safety ----------

func (a *App) insideRoots(p string) bool {
	p = filepath.Clean(p)
	for _, r := range a.cfg.MediaRoots {
		if p == r || strings.HasPrefix(p, r+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// GET /api/v1/admin/browse?path=/media/family -> sub-folders (inside MEDIA_ROOTS only)
func (a *App) handleBrowse(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		roots := []map[string]any{}
		for _, rt := range a.cfg.MediaRoots {
			_, err := os.Stat(rt)
			roots = append(roots, map[string]any{"name": rt, "path": rt, "ok": err == nil})
		}
		writeJSON(w, 200, map[string]any{"path": "", "parent": nil, "dirs": roots})
		return
	}
	p = filepath.Clean(p)
	if !a.insideRoots(p) {
		jsonErr(w, 403, "only folders inside MEDIA_ROOTS can be used")
		return
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		jsonErr(w, 404, err.Error())
		return
	}
	dirs := []map[string]any{}
	for _, e := range entries {
		if !e.IsDir() || skipDir(e.Name()) {
			continue
		}
		dirs = append(dirs, map[string]any{"name": e.Name(), "path": filepath.Join(p, e.Name())})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i]["name"].(string)) < strings.ToLower(dirs[j]["name"].(string))
	})
	var parent any
	for _, rt := range a.cfg.MediaRoots {
		if p == rt {
			parent = ""
		}
	}
	if parent == nil {
		parent = filepath.Dir(p)
	}
	writeJSON(w, 200, map[string]any{"path": p, "parent": parent, "dirs": dirs})
}

// ---------- admin CRUD ----------

type libInput struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Paths         []string `json:"paths"`
	Enabled       *bool    `json:"enabled"`
	Schedule      string   `json:"schedule"`
	IntervalHours int      `json:"interval_hours"`
	DailyHour     int      `json:"daily_hour"`
	Users         []string `json:"users"`
}

func (a *App) validateLib(in *libInput, selfID int) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Name == "" {
		return fmt.Errorf("name is required")
	}
	if !validKind(in.Kind) {
		return fmt.Errorf("view must be albums, videos or photos")
	}
	if len(in.Paths) == 0 {
		return fmt.Errorf("add at least one folder")
	}
	clean := []string{}
	seen := map[string]bool{}
	for _, p := range in.Paths {
		p = filepath.Clean(strings.TrimSpace(p))
		if p == "." || seen[p] {
			continue
		}
		if !a.insideRoots(p) {
			return fmt.Errorf("%s is outside MEDIA_ROOTS (%s)", p, strings.Join(a.cfg.MediaRoots, ", "))
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return fmt.Errorf("%s is not a readable folder", p)
		}
		seen[p] = true
		clean = append(clean, p)
	}
	for i, x := range clean {
		for j, y := range clean {
			if i != j && strings.HasPrefix(x, y+string(os.PathSeparator)) {
				return fmt.Errorf("%s is inside %s: pick one of them", x, y)
			}
		}
	}
	in.Paths = clean
	switch in.Schedule {
	case "", "off":
		in.Schedule = "off"
	case "interval":
		if in.IntervalHours < 1 || in.IntervalHours > 24*30 {
			return fmt.Errorf("scan interval must be between 1 and 720 hours")
		}
	case "daily":
		if in.DailyHour < 0 || in.DailyHour > 23 {
			return fmt.Errorf("daily hour must be 0–23")
		}
	default:
		return fmt.Errorf("schedule must be off, interval or daily")
	}
	if in.IntervalHours == 0 {
		in.IntervalHours = 24
	}
	users := []string{}
	for _, u := range in.Users {
		if uu := a.users.Get(u); uu != nil {
			users = append(users, uu.Name)
		}
	}
	in.Users = users
	return nil
}

func (a *App) libJSON(l *Library) map[string]any {
	var total sql.NullInt64
	var root sql.NullInt64
	var cover sql.NullInt64
	a.db.QueryRow(`SELECT id, total_count, cover_media_id FROM folders WHERE library_id=$1 AND path_id=0 AND rel_path=''`, l.ID).Scan(&root, &total, &cover)
	paths := []map[string]any{}
	for _, p := range l.Paths {
		_, err := os.Stat(p.Path)
		paths = append(paths, map[string]any{"id": p.ID, "path": p.Path, "ok": err == nil})
	}
	m := map[string]any{"id": l.ID, "slug": l.Slug, "name": l.Name, "kind": l.Kind, "enabled": l.Enabled, "paths": paths,
		"schedule": l.Schedule, "interval_hours": l.IntervalHours, "daily_hour": l.DailyHour, "users": l.Users,
		"count": total.Int64, "root_folder_id": nullInt(root), "cover_id": nullInt(cover)}
	if l.LastScanAt != nil {
		m["last_scan_at"] = l.LastScanAt
	}
	if nx := nextScan(l, time.Now()); nx != nil {
		m["next_scan_at"] = nx
	}
	return m
}

func (a *App) handleAdminLibraries(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, l := range a.libs.All() {
		out = append(out, a.libJSON(l))
	}
	users := []string{}
	for _, u := range a.users.All() {
		if !u.Admin {
			users = append(users, u.Name)
		}
	}
	sort.Strings(users)
	writeJSON(w, 200, map[string]any{"libraries": out, "users": users, "media_roots": a.cfg.MediaRoots, "scan_all": a.scanAllJSON(time.Now())})
}

func (a *App) uniqueSlug(name string, selfID int) string {
	base := slugify(name)
	slug := base
	for i := 2; ; i++ {
		l := a.libs.BySlug(slug)
		if l == nil || l.ID == selfID {
			return slug
		}
		slug = base + "-" + strconv.Itoa(i)
	}
}

func (a *App) handleLibraryCreate(w http.ResponseWriter, r *http.Request) {
	var in libInput
	if err := readJSON(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if err := a.validateLib(&in, 0); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	enabled := in.Enabled == nil || *in.Enabled
	tx, err := a.db.Begin()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()
	var id int
	err = tx.QueryRow(`INSERT INTO libraries (slug, name, kind, enabled, schedule, interval_hours, daily_hour, users)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, a.uniqueSlug(in.Name, 0), in.Name, in.Kind, enabled, in.Schedule,
		in.IntervalHours, in.DailyHour, pq.Array(in.Users)).Scan(&id)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	for i, p := range in.Paths {
		if _, err := tx.Exec(`INSERT INTO library_paths (library_id, path, position) VALUES ($1,$2,$3)`, id, p, i); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	a.libs.Load(r.Context())
	l := a.libs.ByID(id)
	if enabled && r.URL.Query().Get("scan") != "0" {
		a.scanner.Enqueue(l.Slug)
	}
	writeJSON(w, 200, a.libJSON(l))
}

func (a *App) handleLibraryUpdate(w http.ResponseWriter, r *http.Request) {
	id := int(pathID(r, "id"))
	old := a.libs.ByID(id)
	if old == nil {
		jsonErr(w, 404, "library not found")
		return
	}
	var in libInput
	if err := readJSON(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if err := a.validateLib(&in, id); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	if a.scanner.Busy(old.Slug) {
		jsonErr(w, 409, "this library is being scanned: cancel or wait for the scan, then save")
		return
	}
	enabled := old.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	tx, err := a.db.Begin()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE libraries SET name=$2, kind=$3, enabled=$4, schedule=$5, interval_hours=$6, daily_hour=$7, users=$8 WHERE id=$1`,
		id, in.Name, in.Kind, enabled, in.Schedule, in.IntervalHours, in.DailyHour, pq.Array(in.Users)); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	// Folders: keep unchanged ones (their index stays), drop removed, add new.
	keep := map[string]bool{}
	for _, p := range in.Paths {
		keep[p] = true
	}
	existing := map[string]bool{}
	var removedIDs []int64
	for _, p := range old.Paths {
		existing[p.Path] = true
		if !keep[p.Path] {
			removedIDs = append(removedIDs, p.ID)
		}
	}
	var thumbIDs []int64
	if len(removedIDs) > 0 {
		rows, err := tx.Query(`SELECT id FROM media WHERE library_id=$1 AND path_id = ANY($2)`, id, pq.Array(removedIDs))
		if err == nil {
			for rows.Next() {
				var mid int64
				rows.Scan(&mid)
				thumbIDs = append(thumbIDs, mid)
			}
			rows.Close()
		}
		tx.Exec(`DELETE FROM media WHERE library_id=$1 AND path_id = ANY($2)`, id, pq.Array(removedIDs))
		tx.Exec(`DELETE FROM folders WHERE library_id=$1 AND path_id = ANY($2)`, id, pq.Array(removedIDs))
		tx.Exec(`DELETE FROM library_paths WHERE id = ANY($1)`, pq.Array(removedIDs))
	}
	added := false
	for i, p := range in.Paths {
		if existing[p] {
			tx.Exec(`UPDATE library_paths SET position=$3 WHERE library_id=$1 AND path=$2`, id, p, i)
			continue
		}
		if _, err := tx.Exec(`INSERT INTO library_paths (library_id, path, position) VALUES ($1,$2,$3)`, id, p, i); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		added = true
	}
	if err := tx.Commit(); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	for _, mid := range thumbIDs {
		removeThumb(a.cfg.DataDir, mid)
	}
	a.libs.Load(r.Context())
	l := a.libs.ByID(id)
	if len(removedIDs) > 0 {
		go a.scanner.finalizeFolders(context.Background(), l)
	}
	if enabled && added {
		a.scanner.Enqueue(l.Slug)
	}
	writeJSON(w, 200, a.libJSON(l))
}

func (a *App) handleLibraryDelete(w http.ResponseWriter, r *http.Request) {
	id := int(pathID(r, "id"))
	l := a.libs.ByID(id)
	if l == nil {
		jsonErr(w, 404, "library not found")
		return
	}
	if a.scanner.Busy(l.Slug) {
		jsonErr(w, 409, "this library is being scanned: cancel the scan first")
		return
	}
	var ids []int64
	rows, err := a.db.Query(`SELECT id FROM media WHERE library_id=$1`, id)
	if err == nil {
		for rows.Next() {
			var mid int64
			rows.Scan(&mid)
			ids = append(ids, mid)
		}
		rows.Close()
	}
	if _, err := a.db.Exec(`DELETE FROM libraries WHERE id=$1`, id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	go func() {
		for _, mid := range ids {
			removeThumb(a.cfg.DataDir, mid)
		}
	}()
	a.libs.Load(r.Context())
	log.Printf("library %q deleted by %s (%d items removed from the index, files untouched)", l.Name, currentUser(r).Name, len(ids))
	writeJSON(w, 200, map[string]any{"ok": true, "removed": len(ids)})
}

// ---------- schedule ----------

// nextScan returns when the library is due next, or nil when no schedule.
func nextScan(l *Library, now time.Time) *time.Time {
	if !l.Enabled {
		return nil
	}
	var last time.Time
	if l.LastStarted != nil {
		last = *l.LastStarted
	}
	switch l.Schedule {
	case "interval":
		if last.IsZero() {
			t := now
			return &t
		}
		t := last.Add(time.Duration(l.IntervalHours) * time.Hour)
		return &t
	case "daily":
		t := time.Date(now.Year(), now.Month(), now.Day(), l.DailyHour, 0, 0, 0, now.Location())
		if !last.Before(t) || now.Sub(t) > time.Hour {
			if now.After(t) {
				t = t.Add(24 * time.Hour)
			}
		}
		return &t
	}
	return nil
}

// ---------- "scan all" schedule ----------
//
// Besides each library's own schedule, all enabled libraries can be scanned together on one
// schedule (Admin → Libraries & scan → Schedule, next to Scan all). Kept in meta as JSON.

type scanAllSchedule struct {
	Schedule      string     `json:"schedule"` // off | interval | daily
	IntervalHours int        `json:"interval_hours"`
	DailyHour     int        `json:"daily_hour"`
	Last          *time.Time `json:"last,omitempty"` // when it last started the scans
}

func (a *App) scanAll() scanAllSchedule {
	s := scanAllSchedule{Schedule: "off", IntervalHours: 24, DailyHour: 3}
	var raw string
	if a.db.QueryRow(`SELECT value FROM meta WHERE key='scan_all'`).Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &s)
	}
	return s
}

func (a *App) saveScanAll(s scanAllSchedule) error {
	raw, _ := json.Marshal(s)
	_, err := a.db.Exec(`INSERT INTO meta (key, value) VALUES ('scan_all', $1) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, string(raw))
	return err
}

// as a library, so nextScan works for it too
func (s scanAllSchedule) lib() *Library {
	return &Library{Enabled: true, Schedule: s.Schedule, IntervalHours: s.IntervalHours, DailyHour: s.DailyHour, LastStarted: s.Last}
}

func (a *App) scanAllJSON(now time.Time) map[string]any {
	s := a.scanAll()
	m := map[string]any{"schedule": s.Schedule, "interval_hours": s.IntervalHours, "daily_hour": s.DailyHour, "last_at": s.Last}
	if nx := nextScan(s.lib(), now); nx != nil {
		m["next_at"] = nx
	}
	return m
}

// PUT /api/v1/admin/scan-schedule {schedule, interval_hours, daily_hour}
func (a *App) handleScanSchedule(w http.ResponseWriter, r *http.Request) {
	var in scanAllSchedule
	if err := readJSON(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	switch in.Schedule {
	case "", "off":
		in.Schedule = "off"
	case "interval":
		if in.IntervalHours < 1 || in.IntervalHours > 24*30 {
			jsonErr(w, 400, "interval must be 1 to 720 hours")
			return
		}
	case "daily":
		if in.DailyHour < 0 || in.DailyHour > 23 {
			jsonErr(w, 400, "hour must be 0 to 23")
			return
		}
	default:
		jsonErr(w, 400, "schedule must be off, interval or daily")
		return
	}
	if in.IntervalHours == 0 {
		in.IntervalHours = 24
	}
	old := a.scanAll()
	in.Last = old.Last
	if in.Schedule == "interval" && (old.Schedule != "interval" || in.Last == nil) {
		now := time.Now() // count the interval from now, not "due at once"
		in.Last = &now
	}
	if err := a.saveScanAll(in); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	log.Printf("scan-all schedule set to %s by %s", in.Schedule, currentUser(r).Name)
	writeJSON(w, 200, a.scanAllJSON(time.Now()))
}

// schedulerLoop checks every minute which libraries are due.
func (a *App) schedulerLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		if sa := a.scanAll(); sa.Schedule != "off" {
			if nx := nextScan(sa.lib(), now); nx != nil && !nx.After(now) && !(sa.Schedule == "daily" && now.Sub(*nx) > time.Hour) {
				log.Printf("scheduled scan: all libraries")
				for _, l := range a.libs.All() {
					if l.Enabled {
						a.scanner.Enqueue(l.Slug)
					}
				}
				sa.Last = &now
				a.saveScanAll(sa)
			}
		}
		for _, l := range a.libs.All() {
			nx := nextScan(l, now)
			if nx == nil || nx.After(now) {
				continue
			}
			if l.Schedule == "daily" && now.Sub(*nx) > time.Hour {
				continue // missed the window (e.g. server was off); wait for tomorrow
			}
			log.Printf("scheduled scan: %s", l.Name)
			a.scanner.Enqueue(l.Slug)
		}
	}
}
