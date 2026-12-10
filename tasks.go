// tasks.go: the Tools task runner.
//
// A plugin never touches files. It looks at the media in a scope (a library or one
// album with its sub-albums) and returns proposed actions. The admin previews them,
// can untick some, and approves. Phos then applies each action itself, keeps the
// index (and so favourites and lists) in step, and writes an undo record per action.
//
// Life of a task:  planning → planned → queued → running → done | failed | cancelled
//                  done/failed/cancelled → undoing → undone
// Tasks survive restarts: "running" goes back to "queued" and finished actions are skipped.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

// ---------- plugin API ----------

// PluginParam describes one setting; the Tools page builds its form from these.
type PluginParam struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Help    string   `json:"help,omitempty"`
	Type    string   `json:"type"` // bool | text | int | select
	Default any      `json:"default"`
	Options []string `json:"options,omitempty"`
}

type PluginInfo struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Version     string        `json:"version"`
	Source      string        `json:"source"`          // builtin | external
	Scope       string        `json:"scope,omitempty"` // "" = library or one album; "albums" = several albums, merged into one
	Params      []PluginParam `json:"params"`
	Error       string        `json:"error,omitempty"`
	Hidden      bool          `json:"-"` // still runs old tasks, not offered for new ones
	Unlisted    bool          `json:"-"` // started from elsewhere in the app, not from the Tools page
}

type Plugin interface {
	Info() PluginInfo
	Plan(ctx context.Context, p *PlanCtx) ([]*Action, error)
}

// Action kinds Phos knows how to apply (and undo).
const (
	actRenameMedia  = "rename_media"   // params: name
	actMoveMedia    = "move_media"     // params: folder_id, name (or folder_id 0 + path_id, dir: a new album there)
	actRenameFolder = "rename_folder"  // params: name
	actTrashMedia   = "trash_media"    // params: reason
	actOptimizeImg  = "optimize_image" // params: max_px, quality, to_jpeg
	actReencode     = "reencode_video" // params: target, bitrate_k
)

// Action is one proposed change.
type Action struct {
	Kind       string         `json:"kind"`
	MediaID    int64          `json:"media_id,omitempty"`
	FolderID   int64          `json:"folder_id,omitempty"`
	Before     string         `json:"before"` // shown in the preview
	After      string         `json:"after"`
	Params     map[string]any `json:"params"`
	SizeBefore int64          `json:"size_before"`
	SizeAfter  int64          `json:"size_after"` // estimate while planned, real when done
}

// PlanCtx is what a plugin gets: the scope, its settings and helpers.
type PlanCtx struct {
	App      *App
	Lib      *Library
	Folder   *folderLoc // nil = whole library
	Params   map[string]any
	progress func(done, total int)

	// A selection instead of the library or album: "scope_albums" (with their sub-albums)
	// and/or "scope_items" (media ids). Set from the selection bar's Tools.
	sel *selScope
}

type selScope struct {
	items  map[int64]bool
	albums []*folderLoc
}

func (p *PlanCtx) selection() *selScope {
	if p.sel != nil {
		return p.sel
	}
	s := &selScope{items: map[int64]bool{}}
	for _, id := range paramIDs(p.Params, "scope_items") {
		s.items[id] = true
	}
	for _, id := range paramIDs(p.Params, "scope_albums") {
		if loc, err := p.App.folderLocation(id); err == nil && loc.libID == p.Lib.ID {
			s.albums = append(s.albums, loc)
		}
	}
	p.sel = s
	return s
}

// active: a selection was given (even if none of it could be found: then nothing matches).
func (p *PlanCtx) selActive() bool {
	return len(paramIDs(p.Params, "scope_items")) > 0 || len(paramIDs(p.Params, "scope_albums")) > 0
}

// inAlbums: rel (a folder, or a file's path) is one of the chosen albums or inside one.
func (s *selScope) inAlbums(pathID int64, rel string, isFolder bool) bool {
	for _, a := range s.albums {
		if a.isRoot {
			return true
		}
		if a.pathID != pathID {
			continue
		}
		if (isFolder && rel == a.rel) || strings.HasPrefix(rel, a.rel+"/") {
			return true
		}
	}
	return false
}

func (p *PlanCtx) Bool(k string) bool {
	switch v := p.Params[k].(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1"
	}
	return false
}
func (p *PlanCtx) Str(k string) string {
	if v, ok := p.Params[k]; ok && v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}
func (p *PlanCtx) Int(k string, def int) int {
	switch v := p.Params[k].(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}
func (p *PlanCtx) Progress(done, total int) {
	if p.progress != nil {
		p.progress(done, total)
	}
}

// scopeMedia / scopeFolder are the rows a plugin works on.
type scopeMedia struct {
	ID, FolderID, PathID          int64
	Rel, Name, Kind, VCodec, ACod string
	Width, Height                 int
	Duration                      float64
	Size, Mtime, Bitrate          int64
	Abs                           string
}

type scopeFolder struct {
	ID, PathID, ParentID int64
	Rel, Name            string
	Depth                int // 1 = album at the top of the library
}

// scopeWhere limits a query on media or folders to the task's scope.
func (p *PlanCtx) scopeWhere(firstArg int, isFolders bool) (string, []any) {
	if p.Folder == nil || p.Folder.isRoot {
		return fmt.Sprintf("library_id=$%d", firstArg), []any{p.Lib.ID}
	}
	self := "folder_id"
	if isFolders {
		self = "id"
	}
	return fmt.Sprintf("library_id=$%d AND path_id=$%d AND (%s=$%d OR left(rel_path, length($%d)+1) = $%d || '/')",
		firstArg, firstArg+1, self, firstArg+2, firstArg+3, firstArg+3), []any{p.Lib.ID, p.Folder.pathID, p.Folder.id, p.Folder.rel}
}

func (p *PlanCtx) Media(ctx context.Context) ([]scopeMedia, error) {
	where, args := p.scopeWhere(1, false)
	rows, err := p.App.db.QueryContext(ctx, `SELECT id, folder_id, path_id, rel_path, name, kind, vcodec, acodec, width, height, duration, size, mtime, bitrate
		FROM media WHERE `+where+` AND thumb_state <> 2 ORDER BY path_id, rel_path`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scopeMedia
	for rows.Next() {
		var m scopeMedia
		if err := rows.Scan(&m.ID, &m.FolderID, &m.PathID, &m.Rel, &m.Name, &m.Kind, &m.VCodec, &m.ACod, &m.Width, &m.Height, &m.Duration, &m.Size, &m.Mtime, &m.Bitrate); err != nil {
			return nil, err
		}
		m.Abs = filepath.Join(p.Lib.Root(m.PathID), filepath.FromSlash(m.Rel))
		if p.selActive() {
			if s := p.selection(); !s.items[m.ID] && !s.inAlbums(m.PathID, m.Rel, false) {
				continue
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (p *PlanCtx) Folders(ctx context.Context) ([]scopeFolder, error) {
	where, args := p.scopeWhere(1, true)
	rows, err := p.App.db.QueryContext(ctx, `SELECT id, path_id, COALESCE(parent_id, 0), rel_path, name FROM folders WHERE `+where+` AND path_id <> 0 ORDER BY path_id, rel_path`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scopeFolder
	for rows.Next() {
		var f scopeFolder
		if err := rows.Scan(&f.ID, &f.PathID, &f.ParentID, &f.Rel, &f.Name); err != nil {
			return nil, err
		}
		f.Depth = strings.Count(f.Rel, "/") + 1
		if p.selActive() && !p.selection().inAlbums(f.PathID, f.Rel, true) {
			continue
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---------- runner ----------

type TaskRunner struct {
	a       *App
	mu      sync.Mutex
	plugins map[string]Plugin
	extErrs []PluginInfo // external plugins that failed to load
	wake    chan struct{}
	busy    map[int]bool                 // library id → a task is changing files there
	cancels map[int64]context.CancelFunc // running or planning task → cancel
	live    map[int64]*liveStatus
}

type liveStatus struct {
	Current string  `json:"current"`
	Pct     float64 `json:"pct"` // progress of the current video encode, 0–100
	Planned int     `json:"planned,omitempty"`
	Total   int     `json:"total,omitempty"`
}

func newTaskRunner(a *App) *TaskRunner {
	r := &TaskRunner{a: a, plugins: map[string]Plugin{}, wake: make(chan struct{}, 1),
		busy: map[int]bool{}, cancels: map[int64]context.CancelFunc{}, live: map[int64]*liveStatus{}}
	for _, p := range []Plugin{&nameCleaner{}, &albumMerger{}, &albumMover{}, &videoJoiner{}, &qualityFinder{}, &photoOptimizer{}, &videoOptimizer{}, &mediaOptimizer{}} {
		r.plugins[p.Info().ID] = p
	}
	r.loadExternal()
	return r
}

// LibraryBusy tells the scanner to wait while a task changes files in this library.
func (r *TaskRunner) LibraryBusy(libID int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy[libID]
}

func (r *TaskRunner) plugin(id string) Plugin {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plugins[id]
}

func (r *TaskRunner) kick() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *TaskRunner) Start(ctx context.Context) {
	db := r.a.db
	db.Exec(`UPDATE tasks SET state='queued' WHERE state='running'`)
	db.Exec(`UPDATE tasks SET state='failed', message='Stopped while planning. Start it again.' WHERE state='planning'`)
	rows, _ := db.Query(`SELECT id FROM tasks WHERE state='undoing'`)
	if rows != nil {
		var ids []int64
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			go r.undo(id)
		}
	}
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			var id int64
			if err := db.QueryRow(`SELECT id FROM tasks WHERE state='queued' ORDER BY id LIMIT 1`).Scan(&id); err == nil {
				r.run(ctx, id)
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-r.wake:
			case <-t.C:
			}
		}
	}()
}

type taskRow struct {
	ID       int64
	Plugin   string
	LibID    int
	FolderID int64
	Params   map[string]any
	State    string
	By       string
}

func (r *TaskRunner) load(id int64) (*taskRow, error) {
	t := &taskRow{ID: id}
	var params []byte
	var folder sql.NullInt64
	err := r.a.db.QueryRow(`SELECT plugin, library_id, folder_id, params, state, created_by FROM tasks WHERE id=$1`, id).
		Scan(&t.Plugin, &t.LibID, &folder, &params, &t.State, &t.By)
	if err != nil {
		return nil, err
	}
	t.FolderID = folder.Int64
	json.Unmarshal(params, &t.Params)
	return t, nil
}

func (r *TaskRunner) setLive(id int64, f func(l *liveStatus)) {
	r.mu.Lock()
	l := r.live[id]
	if l == nil {
		l = &liveStatus{}
		r.live[id] = l
	}
	f(l)
	r.mu.Unlock()
}

// plan runs a plugin in the background and stores its actions.
func (r *TaskRunner) plan(id int64) {
	t, err := r.load(id)
	if err != nil {
		return
	}
	fail := func(msg string) {
		r.a.db.Exec(`UPDATE tasks SET state='failed', message=$2, finished_at=now() WHERE id=$1`, id, msg)
	}
	p := r.plugin(t.Plugin)
	lib := r.a.libByID(t.LibID)
	if p == nil || lib == nil {
		fail("plugin or library not found")
		return
	}
	pc := &PlanCtx{App: r.a, Lib: lib, Params: t.Params}
	if t.FolderID != 0 {
		loc, err := r.a.folderLocation(t.FolderID)
		if err != nil {
			fail("album not found")
			return
		}
		pc.Folder = loc
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.cancels[id] = cancel
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.cancels, id)
		delete(r.live, id)
		r.mu.Unlock()
	}()
	pc.progress = func(done, total int) { r.setLive(id, func(l *liveStatus) { l.Planned, l.Total = done, total }) }
	acts, err := p.Plan(ctx, pc)
	if err != nil {
		if ctx.Err() != nil {
			r.a.db.Exec(`UPDATE tasks SET state='cancelled', finished_at=now() WHERE id=$1`, id)
			return
		}
		fail(err.Error())
		return
	}
	r.stampActions(acts)
	tx, err := r.a.db.Begin()
	if err != nil {
		fail(err.Error())
		return
	}
	stmt, err := tx.Prepare(`INSERT INTO task_actions (task_id, seq, kind, media_id, folder_id, before, after, params, size_before, size_after)
		VALUES ($1,$2,$3,NULLIF($4,0),NULLIF($5,0),$6,$7,$8,$9,$10)`)
	if err != nil {
		tx.Rollback()
		fail(err.Error())
		return
	}
	var before, after int64
	for i, a := range acts {
		pj, _ := json.Marshal(a.Params)
		if _, err := stmt.Exec(id, i, a.Kind, a.MediaID, a.FolderID, a.Before, a.After, pj, a.SizeBefore, a.SizeAfter); err != nil {
			tx.Rollback()
			fail(err.Error())
			return
		}
		before += a.SizeBefore
		after += a.SizeAfter
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		fail(err.Error())
		return
	}
	msg := ""
	if len(acts) == 0 {
		msg = "Nothing to change."
	}
	state := "planned"
	var auto bool
	r.a.db.QueryRow(`SELECT auto_run FROM tasks WHERE id=$1`, id).Scan(&auto)
	if auto && len(acts) > 0 {
		state = "queued" // approved in advance: run without waiting for a click
	}
	r.a.db.Exec(`UPDATE tasks SET state=$6, total=$2, bytes_before=$3, bytes_after=$4, message=$5 WHERE id=$1`, id, len(acts), before, after, msg, state)
	if state == "queued" {
		log.Printf("task %d: plan ready (%d changes), starting automatically", id, len(acts))
		r.kick()
	}
}

// stampActions records each file's or album's path (and file size/date) at planning time,
// so a plan that has gone stale is skipped instead of applied to changed files.
func (r *TaskRunner) stampActions(acts []*Action) {
	var mids, fids []int64
	for _, a := range acts {
		if a.MediaID != 0 {
			mids = append(mids, a.MediaID)
		}
		if a.FolderID != 0 {
			fids = append(fids, a.FolderID)
		}
	}
	type stamp struct {
		rel         string
		size, mtime int64
	}
	ms, fs := map[int64]stamp{}, map[int64]string{}
	if rows, err := r.a.db.Query(`SELECT id, rel_path, size, mtime FROM media WHERE id = ANY($1)`, pqInt64s(mids)); err == nil {
		for rows.Next() {
			var id int64
			var st stamp
			rows.Scan(&id, &st.rel, &st.size, &st.mtime)
			ms[id] = st
		}
		rows.Close()
	}
	if rows, err := r.a.db.Query(`SELECT id, rel_path FROM folders WHERE id = ANY($1)`, pqInt64s(fids)); err == nil {
		for rows.Next() {
			var id int64
			var rel string
			rows.Scan(&id, &rel)
			fs[id] = rel
		}
		rows.Close()
	}
	for _, a := range acts {
		if a.Params == nil {
			a.Params = map[string]any{}
		}
		if st, ok := ms[a.MediaID]; ok && a.MediaID != 0 {
			a.Params["_rel"], a.Params["_size"], a.Params["_mtime"] = st.rel, st.size, st.mtime
		} else if rel, ok := fs[a.FolderID]; ok && a.FolderID != 0 && a.MediaID == 0 {
			a.Params["_rel"] = rel
		}
		// A step that runs after a move or album rename in the same task expects the
		// file at its new path (size and date don't change when a file moves).
		if want, ok := a.Params["_expect_rel"]; ok {
			a.Params["_rel"] = want
			delete(a.Params, "_expect_rel")
		}
	}
}

// stale reports a file that changed after the plan was made.
func stale(a *actRow, m *mediaRow) bool {
	if _, ok := a.Params["_rel"]; !ok {
		return false
	}
	return paramStr(a.Params, "_rel") != m.Rel || paramInt(a.Params, "_size") != m.Size || paramInt(a.Params, "_mtime") != m.Mtime
}

var errStale = fmt.Errorf("%w: changed since the plan was made; plan again", errSkip)

type actRow struct {
	ID       int64
	Kind     string
	MediaID  int64
	FolderID int64
	Params   map[string]any
	State    string
	Undo     map[string]any
}

func (r *TaskRunner) actions(taskID int64, states ...string) ([]*actRow, error) {
	rows, err := r.a.db.Query(`SELECT id, kind, COALESCE(media_id,0), COALESCE(folder_id,0), params, state, COALESCE(undo,'{}')
		FROM task_actions WHERE task_id=$1 AND state = ANY($2) ORDER BY seq`, taskID, pqStrings(states))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*actRow
	for rows.Next() {
		a := &actRow{}
		var p, u []byte
		if err := rows.Scan(&a.ID, &a.Kind, &a.MediaID, &a.FolderID, &p, &a.State, &u); err != nil {
			return nil, err
		}
		json.Unmarshal(p, &a.Params)
		json.Unmarshal(u, &a.Undo)
		if a.Undo == nil {
			a.Undo = map[string]any{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *TaskRunner) saveUndo(a *actRow, state string) {
	u, _ := json.Marshal(a.Undo)
	r.a.db.Exec(`UPDATE task_actions SET undo=$2, state=$3 WHERE id=$1`, a.ID, u, state)
}

func (r *TaskRunner) finishAction(taskID int64, a *actRow, err error, sizeAfter int64) {
	u, _ := json.Marshal(a.Undo)
	if err != nil {
		state := "failed"
		if errors.Is(err, errSkip) {
			state = "skipped"
		}
		r.a.db.Exec(`UPDATE task_actions SET state=$2, error=$3, undo=$4, done_at=now() WHERE id=$1`, a.ID, state, strings.TrimPrefix(err.Error(), errSkip.Error()+": "), u)
		if state == "failed" {
			r.a.db.Exec(`UPDATE tasks SET failed=failed+1 WHERE id=$1`, taskID)
		} else {
			r.a.db.Exec(`UPDATE tasks SET done=done+1 WHERE id=$1`, taskID)
		}
		return
	}
	r.a.db.Exec(`UPDATE task_actions SET state='done', error='', undo=$2, size_after=CASE WHEN $3 > 0 THEN $3 ELSE size_after END, done_at=now() WHERE id=$1`, a.ID, u, sizeAfter)
	r.a.db.Exec(`UPDATE tasks SET done=done+1 WHERE id=$1`, taskID)
}

var errSkip = errors.New("skipped")

// run applies an approved task.
func (r *TaskRunner) run(parent context.Context, id int64) {
	t, err := r.load(id)
	if err != nil {
		return
	}
	lib := r.a.libByID(t.LibID)
	if lib == nil {
		r.a.db.Exec(`UPDATE tasks SET state='failed', message='library not found', finished_at=now() WHERE id=$1`, id)
		return
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	r.mu.Lock()
	r.cancels[id] = cancel
	r.busy[lib.ID] = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.cancels, id)
		delete(r.busy, lib.ID)
		delete(r.live, id)
		r.mu.Unlock()
	}()
	// Never change files while a scan of the same library runs.
	for r.a.scanner.Busy(lib.Slug) {
		r.setLive(id, func(l *liveStatus) { l.Current = "waiting for the scan to finish" })
		select {
		case <-ctx.Done():
			r.a.db.Exec(`UPDATE tasks SET state='cancelled', finished_at=now() WHERE id=$1`, id)
			return
		case <-time.After(3 * time.Second):
		}
	}
	r.a.db.Exec(`UPDATE tasks SET state='running', started_at=COALESCE(started_at, now()), message='' WHERE id=$1`, id)
	log.Printf("task %d (%s) on %s: running", id, t.Plugin, lib.Name)

	acts, err := r.actions(id, "pending", "committing")
	if err != nil {
		r.a.db.Exec(`UPDATE tasks SET state='failed', message=$2, finished_at=now() WHERE id=$1`, id, err.Error())
		return
	}
	by := "tool: " + t.Plugin
	srcDirs := map[string]bool{}
	var quick, images, videos []*actRow
	for _, a := range acts {
		switch a.Kind {
		case actOptimizeImg:
			images = append(images, a)
		case actReencode, actJoinVideos:
			videos = append(videos, a)
		default:
			quick = append(quick, a)
		}
	}
	// 1) renames and moves, in plan order (they are fast and change paths).
	for _, a := range quick {
		if ctx.Err() != nil {
			break
		}
		r.setLive(id, func(l *liveStatus) { l.Current, l.Pct = a.Kind, 0 })
		dir, err := r.apply(ctx, lib, a, by, id)
		if dir != "" {
			srcDirs[dir] = true
		}
		r.finishAction(id, a, err, 0)
	}
	// 2) images and videos at the same time, one of each (like PARALLEL=1).
	var wg sync.WaitGroup
	lane := func(list []*actRow) {
		defer wg.Done()
		for _, a := range list {
			if ctx.Err() != nil {
				return
			}
			size, err := r.applyContent(ctx, lib, a, by, id)
			if errors.Is(err, errReview) {
				u, _ := json.Marshal(a.Undo)
				r.a.db.Exec(`UPDATE task_actions SET state='review', error='', undo=$2, size_after=$3 WHERE id=$1`, a.ID, u, size)
				continue
			}
			if ctx.Err() != nil && err != nil {
				// Cancelled mid-way: leave it pending so it can run again.
				r.a.db.Exec(`UPDATE task_actions SET state='pending' WHERE id=$1 AND state<>'committing'`, a.ID)
				return
			}
			r.finishAction(id, a, err, size)
		}
	}
	wg.Add(2)
	go lane(images)
	go lane(videos)
	wg.Wait()

	r.removeEmptyDirs(lib, srcDirs)
	r.a.scanner.finalizeFolders(context.Background(), lib)
	if done, err := r.actions(id, "done"); err == nil {
		for _, lid := range movedLibraries(done) {
			if l := r.a.libByID(lid); l != nil && l.ID != lib.ID {
				r.a.scanner.finalizeFolders(context.Background(), l)
			}
		}
	}
	r.refreshTotals(id)
	if ctx.Err() != nil {
		r.a.db.Exec(`UPDATE tasks SET state='cancelled', finished_at=now() WHERE id=$1`, id)
		log.Printf("task %d: cancelled", id)
		return
	}
	if t.Plugin == "video-join" {
		var conv []int64
		if done, err := r.actions(id, "done"); err == nil {
			for _, a := range done {
				if a.Kind == actJoinVideos && a.Params["convert"] == true && a.Params["review"] != true {
					conv = append(conv, a.MediaID)
				}
			}
		}
		r.followUpConvert(lib.ID, conv)
	}
	var toReview int
	r.a.db.QueryRow(`SELECT count(*) FROM task_actions WHERE task_id=$1 AND state='review'`, id).Scan(&toReview)
	if toReview > 0 {
		r.a.db.Exec(`UPDATE tasks SET state='review', message='', finished_at=now() WHERE id=$1`, id)
		log.Printf("task %d: %d result(s) wait for review", id, toReview)
		return
	}
	r.a.db.Exec(`UPDATE tasks SET state='done', finished_at=now() WHERE id=$1`, id)
	log.Printf("task %d: done", id)
}

func (r *TaskRunner) refreshTotals(id int64) {
	r.a.db.Exec(`UPDATE tasks SET
		done = (SELECT count(*) FROM task_actions WHERE task_id=$1 AND state IN ('done','skipped')),
		failed = (SELECT count(*) FROM task_actions WHERE task_id=$1 AND state='failed'),
		bytes_after = (SELECT COALESCE(sum(CASE WHEN state='done' THEN size_after ELSE size_before END),0) FROM task_actions WHERE task_id=$1 AND state<>'excluded'),
		bytes_before = (SELECT COALESCE(sum(size_before),0) FROM task_actions WHERE task_id=$1 AND state<>'excluded')
		WHERE id=$1`, id)
}

// ---------- applying actions ----------

func (r *TaskRunner) mediaByID(id int64) (*mediaRow, error) {
	m := &mediaRow{}
	err := r.a.db.QueryRow(`SELECT id, folder_id, library_id, path_id, rel_path, name, kind, quality, vcodec, acodec, width, height, duration, size, mtime, bitrate
		FROM media WHERE id=$1`, id).Scan(&m.ID, &m.FolderID, &m.LibID, &m.PathID, &m.Rel, &m.Name, &m.Kind, &m.Quality, &m.VCodec, &m.ACodec,
		&m.Width, &m.Height, &m.Duration, &m.Size, &m.Mtime, &m.Bitrate)
	if err != nil {
		return nil, fmt.Errorf("%w: the file is no longer in the library", errSkip)
	}
	return m, nil
}

func paramStr(p map[string]any, k string) string {
	if v, ok := p[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}
func paramInt(p map[string]any, k string) int64 {
	switch v := p[k].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func validFileName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\\\x00") && !strings.HasPrefix(n, ".")
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// sameFile is true when only the letter case differs and the disk treats them as one file.
func sameFile(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

// apply runs one rename/move/trash action. Returns the folder a file left (for empty-dir cleanup).
func (r *TaskRunner) apply(ctx context.Context, lib *Library, a *actRow, by string, taskID int64) (string, error) {
	db := r.a.db
	switch a.Kind {
	case actRenameMedia, actMoveMedia:
		m, err := r.mediaByID(a.MediaID)
		if err != nil {
			return "", err
		}
		if stale(a, m) {
			return "", errStale
		}
		name := paramStr(a.Params, "name")
		if name == "" {
			name = m.Name
		}
		if !validFileName(name) || mediaKind(name) != m.Kind {
			return "", fmt.Errorf("bad new name %q", name)
		}
		destFolder, destPath := m.FolderID, m.PathID
		destDir := path.Dir(m.Rel)
		madeDir := false
		if a.Kind == actMoveMedia && paramInt(a.Params, "folder_id") == 0 {
			// Into an album that may not exist yet (made here).
			dir, pid := paramStr(a.Params, "dir"), paramInt(a.Params, "path_id")
			if dir == "" || strings.HasPrefix(dir, "/") || strings.Contains("/"+dir+"/", "/../") || lib.Root(pid) == "" {
				return "", fmt.Errorf("bad destination %q", dir)
			}
			madeDir = !exists(filepath.Join(lib.Root(pid), filepath.FromSlash(dir)))
			fid, err := r.ensureFolderRow(lib, pid, dir)
			if err != nil {
				return "", err
			}
			a.Params["folder_id"] = fid
		}
		if a.Kind == actMoveMedia {
			loc, err := r.a.folderLocation(paramInt(a.Params, "folder_id"))
			if err != nil {
				return "", fmt.Errorf("%w: the destination album is gone", errSkip)
			}
			destFolder, destDir = loc.id, loc.rel
			if !loc.isRoot {
				destPath = loc.pathID
			}
		}
		if destDir == "." {
			destDir = ""
		}
		newRel := path.Join(destDir, name)
		if newRel == m.Rel && destFolder == m.FolderID {
			return "", fmt.Errorf("%w: already done", errSkip)
		}
		src := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
		dst := filepath.Join(lib.Root(destPath), filepath.FromSlash(newRel))
		if exists(dst) && !sameFile(src, dst) {
			return "", fmt.Errorf("a file named %s is already there", name)
		}
		if err := moveFile(src, dst); err != nil {
			return "", err
		}
		a.Undo = map[string]any{"name": m.Name, "folder_id": m.FolderID, "path_id": m.PathID, "rel": m.Rel}
		if madeDir {
			a.Undo["made_dir"] = filepath.Dir(dst)
		}
		if _, err := db.Exec(`UPDATE media SET folder_id=$2, path_id=$3, rel_path=$4, name=$5, sort_name=$6 WHERE id=$1`,
			m.ID, destFolder, destPath, newRel, name, strings.ToLower(name)); err != nil {
			moveFile(dst, src)
			return "", err
		}
		if destFolder != m.FolderID {
			return filepath.Dir(src), nil
		}
		return "", nil

	case actRenameFolder:
		var pathID int64
		var rel string
		if err := db.QueryRow(`SELECT path_id, rel_path FROM folders WHERE id=$1`, a.FolderID).Scan(&pathID, &rel); err != nil {
			return "", fmt.Errorf("%w: the album is gone", errSkip)
		}
		if want, ok := a.Params["_rel"]; ok && fmt.Sprint(want) != rel {
			return "", errStale
		}
		name := paramStr(a.Params, "name")
		if rel == "" || pathID == 0 || !validFileName(name) {
			return "", fmt.Errorf("bad album name %q", name)
		}
		parent := path.Dir(rel)
		if parent == "." {
			parent = ""
		}
		newRel := path.Join(parent, name)
		if newRel == rel {
			return "", fmt.Errorf("%w: already done", errSkip)
		}
		root := lib.Root(pathID)
		src, dst := filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(newRel))
		if exists(dst) && !sameFile(src, dst) {
			return "", fmt.Errorf("an album named %s is already there", name)
		}
		if err := os.Rename(src, dst); err != nil {
			return "", err
		}
		a.Undo = map[string]any{"name": path.Base(rel)}
		if err := r.renameFolderRows(lib.ID, pathID, a.FolderID, rel, newRel); err != nil {
			os.Rename(dst, src)
			return "", err
		}
		return "", nil

	case actMoveFolder:
		return "", r.applyMoveFolder(ctx, a)

	case actTrashMedia:
		m, err := r.mediaByID(a.MediaID)
		if err != nil {
			return "", err
		}
		if stale(a, m) {
			return "", errStale
		}
		tid, err := r.a.trashMedia(m, lib, by)
		if err != nil {
			return "", err
		}
		a.Undo = map[string]any{"trash_id": tid}
		return "", nil
	}
	return "", fmt.Errorf("unknown action %q", a.Kind)
}

// renameFolderRows moves a folder and everything below it to a new relative path in the index.
func (r *TaskRunner) renameFolderRows(libID int, pathID, folderID int64, oldRel, newRel string) error {
	tx, err := r.a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE folders SET rel_path = $4 || substr(rel_path, length($3)+1)
		WHERE library_id=$1 AND path_id=$2 AND left(rel_path, length($3)+1) = $3 || '/'`, libID, pathID, oldRel, newRel); err != nil {
		return err
	}
	name := path.Base(newRel)
	if _, err := tx.Exec(`UPDATE folders SET rel_path=$2, name=$3, sort_name=$4 WHERE id=$1`, folderID, newRel, name, strings.ToLower(name)); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE media SET rel_path = $4 || substr(rel_path, length($3)+1)
		WHERE library_id=$1 AND path_id=$2 AND left(rel_path, length($3)+1) = $3 || '/'`, libID, pathID, oldRel, newRel); err != nil {
		return err
	}
	return tx.Commit()
}

// removeEmptyDirs deletes folders that a flatten left empty (bottom-up), and their index rows.
func (r *TaskRunner) removeEmptyDirs(lib *Library, dirs map[string]bool) {
	list := make([]string, 0, len(dirs))
	for d := range dirs {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	for _, d := range list {
		for {
			root := ""
			for _, p := range lib.Paths {
				if strings.HasPrefix(d, p.Path+string(filepath.Separator)) {
					root = p.Path
				}
			}
			if root == "" || d == root {
				break
			}
			ents, err := os.ReadDir(d)
			if err != nil || len(ents) > 0 {
				break
			}
			if os.Remove(d) != nil {
				break
			}
			rel := filepath.ToSlash(strings.TrimPrefix(d, root+string(filepath.Separator)))
			for _, p := range lib.Paths {
				if p.Path == root {
					r.a.db.Exec(`DELETE FROM folders WHERE library_id=$1 AND path_id=$2 AND rel_path=$3
						AND NOT EXISTS (SELECT 1 FROM media WHERE folder_id=folders.id)`, lib.ID, p.ID, rel)
				}
			}
			d = filepath.Dir(d)
		}
	}
}

// ensureFolderRow returns the index row for a folder, creating missing rows (used by undo after a flatten).
func (r *TaskRunner) ensureFolderRow(lib *Library, pathID int64, rel string) (int64, error) {
	db := r.a.db
	var parent int64
	if err := db.QueryRow(`SELECT id FROM folders WHERE library_id=$1 AND path_id=0 AND rel_path=''`, lib.ID).Scan(&parent); err != nil {
		return 0, err
	}
	if rel == "" || rel == "." {
		return parent, nil
	}
	cur := ""
	for _, seg := range strings.Split(rel, "/") {
		cur = path.Join(cur, seg)
		var id int64
		err := db.QueryRow(`INSERT INTO folders (library_id, path_id, parent_id, rel_path, name, sort_name)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (library_id, path_id, rel_path) DO UPDATE SET parent_id=EXCLUDED.parent_id RETURNING id`,
			lib.ID, pathID, parent, cur, seg, strings.ToLower(seg)).Scan(&id)
		if err != nil {
			return 0, err
		}
		parent = id
	}
	return parent, nil
}

// trashMedia moves a file to the bin and removes it from the index.
func (a *App) trashMedia(m *mediaRow, lib *Library, by string) (int64, error) {
	tid, err := a.trashFile(lib, m.PathID, m.Rel, m.Name, m.Kind, m.Size, by)
	if err != nil {
		return 0, err
	}
	if th := findThumb(a.cfg.DataDir, m.ID); th != "" && tid > 0 {
		moveFile(th, trashThumbPath(a.cfg.DataDir, tid))
	}
	removeThumb(a.cfg.DataDir, m.ID)
	a.db.Exec(`DELETE FROM media WHERE id=$1`, m.ID)
	return tid, nil
}

// trashFile moves one file into <library folder>/.trash/<token>/ and records it. The index is not touched.
func (a *App) trashFile(lib *Library, pathID int64, rel, name, kind string, size int64, by string) (int64, error) {
	root := lib.Root(pathID)
	token := fmt.Sprintf("%d_%d", time.Now().UnixNano(), pathID)
	src := filepath.Join(root, filepath.FromSlash(rel))
	dst := filepath.Join(root, ".trash", token, filepath.FromSlash(rel))
	if err := moveFile(src, dst); err != nil {
		return 0, err
	}
	var tid int64
	err := a.db.QueryRow(`INSERT INTO trash (library_id, library_name, root, orig_rel_path, trash_token, name, kind, size, deleted_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, lib.ID, lib.Name, root, rel, token, name, kind, size, by).Scan(&tid)
	if err != nil {
		moveFile(dst, src)
		return 0, err
	}
	return tid, nil
}

// untrashFile puts a file from the bin back where it was (the index is not touched).
func (a *App) untrashFile(tid int64) (root, rel string, err error) {
	var token string
	if err := a.db.QueryRow(`SELECT root, orig_rel_path, trash_token FROM trash WHERE id=$1`, tid).Scan(&root, &rel, &token); err != nil {
		return "", "", fmt.Errorf("the original is no longer in the bin")
	}
	src := filepath.Join(root, ".trash", token, filepath.FromSlash(rel))
	dst := filepath.Join(root, filepath.FromSlash(rel))
	if exists(dst) {
		return "", "", fmt.Errorf("a file is already at %s", rel)
	}
	if err := moveFile(src, dst); err != nil {
		return "", "", err
	}
	os.RemoveAll(filepath.Join(root, ".trash", token))
	os.Remove(trashThumbPath(a.cfg.DataDir, tid))
	a.db.Exec(`DELETE FROM trash WHERE id=$1`, tid)
	return root, rel, nil
}

// ---------- undo ----------

func (r *TaskRunner) undo(id int64) {
	t, err := r.load(id)
	if err != nil {
		return
	}
	lib := r.a.libByID(t.LibID)
	if lib == nil {
		return
	}
	r.mu.Lock()
	if r.busy[lib.ID] {
		r.mu.Unlock()
		return
	}
	r.busy[lib.ID] = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.busy, lib.ID)
		r.mu.Unlock()
	}()
	for r.a.scanner.Busy(lib.Slug) {
		time.Sleep(3 * time.Second)
	}
	r.a.db.Exec(`UPDATE tasks SET state='undoing' WHERE id=$1`, id)
	acts, _ := r.actions(id, "done")
	failed := 0
	refresh := map[string]bool{}
	for i := len(acts) - 1; i >= 0; i-- {
		a := acts[i]
		if err := r.undoOne(lib, a, refresh); err != nil {
			failed++
			r.a.db.Exec(`UPDATE task_actions SET error=$2 WHERE id=$1`, a.ID, "undo: "+err.Error())
			continue
		}
		r.a.db.Exec(`UPDATE task_actions SET state='undone', error='' WHERE id=$1`, a.ID)
	}
	for k := range refresh {
		parts := strings.SplitN(k, "|", 2)
		pid, _ := strconv.ParseInt(parts[0], 10, 64)
		r.a.scanner.RefreshFolder(lib, pid, parts[1])
	}
	r.a.scanner.finalizeFolders(context.Background(), lib)
	for _, lid := range movedLibraries(acts) {
		if l := r.a.libByID(lid); l != nil && l.ID != lib.ID {
			r.a.scanner.finalizeFolders(context.Background(), l)
		}
	}
	msg := ""
	if failed > 0 {
		msg = fmt.Sprintf("%d changes could not be undone", failed)
	}
	r.a.db.Exec(`UPDATE tasks SET state='undone', message=$2, finished_at=now() WHERE id=$1`, id, msg)
}

func (r *TaskRunner) undoOne(lib *Library, a *actRow, refresh map[string]bool) error {
	db := r.a.db
	switch a.Kind {
	case actRenameMedia, actMoveMedia:
		m, err := r.mediaByID(a.MediaID)
		if err != nil {
			return err
		}
		oldRel := paramStr(a.Undo, "rel")
		oldPath := paramInt(a.Undo, "path_id")
		oldName := paramStr(a.Undo, "name")
		if oldRel == "" {
			return fmt.Errorf("no undo information")
		}
		src := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
		dst := filepath.Join(lib.Root(oldPath), filepath.FromSlash(oldRel))
		if exists(dst) && !sameFile(src, dst) {
			return fmt.Errorf("a file is already at %s", oldRel)
		}
		dir := path.Dir(oldRel)
		if dir == "." {
			dir = ""
		}
		folderID, err := r.ensureFolderRow(lib, oldPath, dir)
		if err != nil {
			return err
		}
		if err := moveFile(src, dst); err != nil {
			return err
		}
		_, err = db.Exec(`UPDATE media SET folder_id=$2, path_id=$3, rel_path=$4, name=$5, sort_name=$6 WHERE id=$1`,
			m.ID, folderID, oldPath, oldRel, oldName, strings.ToLower(oldName))
		if d := paramStr(a.Undo, "made_dir"); err == nil && d != "" {
			r.removeEmptyDirs(lib, map[string]bool{d: true}) // the album this task made, once empty
		}
		return err
	case actRenameFolder:
		var pathID int64
		var rel string
		if err := db.QueryRow(`SELECT path_id, rel_path FROM folders WHERE id=$1`, a.FolderID).Scan(&pathID, &rel); err != nil {
			return fmt.Errorf("the album is gone")
		}
		parent := path.Dir(rel)
		if parent == "." {
			parent = ""
		}
		oldRel := path.Join(parent, paramStr(a.Undo, "name"))
		root := lib.Root(pathID)
		src, dst := filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(oldRel))
		if exists(dst) && !sameFile(src, dst) {
			return fmt.Errorf("an album is already at %s", oldRel)
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
		return r.renameFolderRows(lib.ID, pathID, a.FolderID, rel, oldRel)
	case actTrashMedia:
		root, rel, err := r.a.untrashFile(paramInt(a.Undo, "trash_id"))
		if err != nil {
			return err
		}
		for _, p := range lib.Paths {
			if p.Path == root {
				d := path.Dir(rel)
				if d == "." {
					d = ""
				}
				refresh[strconv.FormatInt(p.ID, 10)+"|"+d] = true
			}
		}
		return nil
	case actOptimizeImg, actReencode:
		return r.undoReplace(lib, a)
	case actMoveFolder:
		return r.undoMoveFolder(a)
	case actJoinVideos:
		return r.undoJoin(lib, a, refresh)
	}
	return fmt.Errorf("unknown action")
}

// ---------- HTTP API (admin) ----------

func (a *App) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("reload") == "1" {
		a.tasks.loadExternal()
	}
	a.tasks.mu.Lock()
	out := []PluginInfo{}
	for _, p := range a.tasks.plugins {
		if info := p.Info(); !info.Hidden && !info.Unlisted {
			out = append(out, info)
		}
	}
	out = append(out, a.tasks.extErrs...)
	a.tasks.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source == "builtin"
		}
		return out[i].Name < out[j].Name
	})
	writeJSON(w, 200, map[string]any{"plugins": out, "plugins_dir": a.cfg.PluginsDir})
}

func (a *App) taskJSON(rows *sql.Rows) (map[string]any, error) {
	var id, folder sql.NullInt64
	var plugin, state, msg, by, libName, folderRel string
	var libID, total, done, failed int
	var bb, ba int64
	var params []byte
	var created time.Time
	var started, finished sql.NullTime
	var auto bool
	if err := rows.Scan(&id, &plugin, &libID, &folder, &params, &state, &msg, &total, &done, &failed, &bb, &ba, &by, &created, &started, &finished, &libName, &folderRel, &auto); err != nil {
		return nil, err
	}
	var p map[string]any
	json.Unmarshal(params, &p)
	m := map[string]any{"id": id.Int64, "plugin": plugin, "library_id": libID, "library": libName, "folder_id": folder.Int64, "folder": folderRel,
		"params": p, "state": state, "message": msg, "total": total, "done": done, "failed": failed,
		"bytes_before": bb, "bytes_after": ba, "created_by": by, "created_at": created, "auto_run": auto}
	if started.Valid {
		m["started_at"] = started.Time
	}
	if finished.Valid {
		m["finished_at"] = finished.Time
	}
	if pl := a.tasks.plugin(plugin); pl != nil {
		m["plugin_name"] = pl.Info().Name
	} else {
		m["plugin_name"] = plugin
	}
	a.tasks.mu.Lock()
	if l := a.tasks.live[id.Int64]; l != nil {
		cp := *l
		m["live"] = cp
	}
	a.tasks.mu.Unlock()
	return m, nil
}

const taskCols = `t.id, t.plugin, t.library_id, t.folder_id, t.params, t.state, t.message, t.total, t.done, t.failed, t.bytes_before, t.bytes_after,
	t.created_by, t.created_at, t.started_at, t.finished_at, COALESCE(l.name,''), COALESCE(NULLIF(f.title,''), f.rel_path, ''), t.auto_run`
const taskFrom = ` FROM tasks t LEFT JOIN libraries l ON l.id=t.library_id LEFT JOIN folders f ON f.id=t.folder_id `

func (a *App) handleTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`SELECT ` + taskCols + taskFrom + ` ORDER BY t.id DESC LIMIT 100`)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		m, err := a.taskJSON(rows)
		if err == nil {
			out = append(out, m)
		}
	}
	writeJSON(w, 200, out)
}

func (a *App) handleTaskCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Plugin    string         `json:"plugin"`
		LibraryID int            `json:"library_id"`
		FolderID  int64          `json:"folder_id"`
		Params    map[string]any `json:"params"`
		AutoRun   bool           `json:"auto_run"` // start as soon as the plan is ready (no approval)
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if pl := a.tasks.plugin(body.Plugin); pl == nil || pl.Info().Hidden {
		jsonErr(w, 404, "plugin not found")
		return
	}
	if body.FolderID != 0 {
		loc, err := a.folderLocation(body.FolderID)
		if err != nil {
			jsonErr(w, 404, "album not found")
			return
		}
		body.LibraryID = loc.libID
		if loc.isRoot {
			body.FolderID = 0
		}
	}
	if a.libByID(body.LibraryID) == nil {
		jsonErr(w, 404, "library not found")
		return
	}
	if body.Params == nil {
		body.Params = map[string]any{}
	}
	// Settings left out get the tool's defaults (e.g. the Join button sends only the videos,
	// and should still wait for approval like the form does).
	for _, prm := range a.tasks.plugin(body.Plugin).Info().Params {
		if _, ok := body.Params[prm.Key]; !ok && prm.Default != nil {
			body.Params[prm.Key] = prm.Default
		}
	}
	if pl := a.tasks.plugin(body.Plugin); pl.Info().Scope == "albums" {
		n := len(paramIDs(body.Params, "albums"))
		if body.Plugin == "album-merge" && (body.FolderID == 0 || n < 2) {
			jsonErr(w, 400, "choose at least two albums, and the one to merge into")
			return
		}
		if n == 0 {
			jsonErr(w, 400, "choose the albums")
			return
		}
	}
	pj, _ := json.Marshal(body.Params)
	var id int64
	var folder any
	if body.FolderID != 0 {
		folder = body.FolderID
	}
	if err := a.db.QueryRow(`INSERT INTO tasks (plugin, library_id, folder_id, params, state, created_by, auto_run) VALUES ($1,$2,$3,$4,'planning',$5,$6) RETURNING id`,
		body.Plugin, body.LibraryID, folder, pj, currentUser(r).Name, body.AutoRun).Scan(&id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	go a.tasks.plan(id)
	writeJSON(w, 200, map[string]any{"id": id})
}

func (a *App) handleTask(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	rows, err := a.db.Query(`SELECT `+taskCols+taskFrom+` WHERE t.id=$1`, id)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	var task map[string]any
	if rows.Next() {
		task, err = a.taskJSON(rows)
	}
	rows.Close()
	if task == nil || err != nil {
		jsonErr(w, 404, "task not found")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	size := 200
	state := q.Get("state")
	where := `task_id=$1`
	args := []any{id}
	if state != "" {
		where += ` AND state=$2`
		args = append(args, state)
	}
	var count int
	a.db.QueryRow(`SELECT count(*) FROM task_actions WHERE `+where, args...).Scan(&count)
	counts := map[string]int{}
	cr, _ := a.db.Query(`SELECT state, count(*) FROM task_actions WHERE task_id=$1 GROUP BY state`, id)
	if cr != nil {
		for cr.Next() {
			var s string
			var n int
			cr.Scan(&s, &n)
			counts[s] = n
		}
		cr.Close()
	}
	args = append(args, size, (page-1)*size)
	ar, err := a.db.Query(fmt.Sprintf(`SELECT id, kind, COALESCE(media_id,0), before, after, state, error, size_before, size_after,
		COALESCE((params->>'total')::float8, 0), COALESCE(params->'why', 'null'), COALESCE(params->'facts', 'null')
		FROM task_actions WHERE %s ORDER BY seq LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer ar.Close()
	acts := []map[string]any{}
	for ar.Next() {
		var aid, mid, sb, sa int64
		var kind, before, after, st, e string
		var why, facts json.RawMessage
		var dur float64
		if err := ar.Scan(&aid, &kind, &mid, &before, &after, &st, &e, &sb, &sa, &dur, &why, &facts); err == nil {
			acts = append(acts, map[string]any{"id": aid, "kind": kind, "media_id": mid, "before": before, "after": after, "state": st, "error": e, "size_before": sb, "size_after": sa, "duration": dur, "why": why, "facts": facts})
		}
	}
	writeJSON(w, 200, map[string]any{"task": task, "actions": acts, "count": count, "page": page, "size": size, "counts": counts})
}

// POST /admin/tasks/{id}/{run|cancel|undo}
func (a *App) handleTaskCommand(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	t, err := a.tasks.load(id)
	if err != nil {
		jsonErr(w, 404, "task not found")
		return
	}
	switch r.PathValue("cmd") {
	case "run":
		if t.State != "planned" && t.State != "cancelled" && t.State != "failed" {
			jsonErr(w, 409, "this task can't be started now")
			return
		}
		var pending int
		a.db.QueryRow(`SELECT count(*) FROM task_actions WHERE task_id=$1 AND state IN ('pending','committing')`, id).Scan(&pending)
		if pending == 0 {
			jsonErr(w, 409, "nothing left to do")
			return
		}
		a.db.Exec(`UPDATE tasks SET state='queued', message='', finished_at=NULL WHERE id=$1`, id)
		a.tasks.kick()
	case "cancel":
		a.tasks.mu.Lock()
		c := a.tasks.cancels[id]
		a.tasks.mu.Unlock()
		if c != nil {
			c()
		} else if t.State == "planned" || t.State == "queued" {
			a.db.Exec(`UPDATE tasks SET state='cancelled', finished_at=now() WHERE id=$1`, id)
		}
	case "undo":
		if t.State != "done" && t.State != "failed" && t.State != "cancelled" && t.State != "review" {
			jsonErr(w, 409, "this task can't be undone now")
			return
		}
		a.tasks.rejectAllReviews(id)
		go a.tasks.undo(id)
	default:
		jsonErr(w, 404, "not found")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /admin/tasks/{id}/actions {ids, include}: tick or untick actions in a planned task.
func (a *App) handleTaskActions(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var body struct {
		IDs     []int64 `json:"ids"`
		All     bool    `json:"all"`
		Include bool    `json:"include"`
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	from, to := "pending", "excluded"
	if body.Include {
		from, to = "excluded", "pending"
	}
	if body.All {
		a.db.Exec(`UPDATE task_actions SET state=$3 WHERE task_id=$1 AND state=$2`, id, from, to)
	} else {
		a.db.Exec(`UPDATE task_actions SET state=$4 WHERE task_id=$1 AND id = ANY($2) AND state=$3`, id, pqInt64s(body.IDs), from, to)
	}
	a.tasks.refreshTotals(id)
	a.db.Exec(`UPDATE tasks SET done=0, failed=0 WHERE id=$1 AND state='planned'`, id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleTaskDelete(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	t, err := a.tasks.load(id)
	if err != nil {
		jsonErr(w, 404, "task not found")
		return
	}
	switch t.State {
	case "planning", "queued", "running", "undoing":
		jsonErr(w, 409, "stop the task first")
		return
	}
	a.tasks.rejectAllReviews(id) // throw away joined videos nobody approved
	a.db.Exec(`DELETE FROM tasks WHERE id=$1`, id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func pqStrings(v []string) any { return pq.Array(v) }
func pqInt64s(v []int64) any   { return pq.Array(v) }
