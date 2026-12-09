// trash.go: the bin: move to .trash, restore, delete forever and the hourly purge.

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lib/pq"
)

func trashThumbPath(dataDir string, tid int64) string {
	return filepath.Join(dataDir, "thumbs", "trash", strconv.FormatInt(tid, 10)+".img")
}

// moveFile renames, falling back to copy+delete across filesystems.
func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	var le *os.LinkError
	if errors.As(err, &le) && errors.Is(le.Err, syscall.EXDEV) {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			os.Remove(dst)
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		return os.Remove(src)
	}
	return err
}

// POST /api/v1/media/delete {ids:[...]} (admin): moves files to <library>/.trash
func (a *App) handleDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	moved := 0
	var failed []string
	touched := map[int]bool{}
	for _, id := range body.IDs {
		m, lib, ok := a.loadMedia(r, id)
		if !ok {
			continue
		}
		token := fmt.Sprintf("%d_%d", time.Now().UnixNano(), id)
		root := lib.Root(m.PathID)
		src := filepath.Join(root, filepath.FromSlash(m.Rel))
		dst := filepath.Join(root, ".trash", token, filepath.FromSlash(m.Rel))
		if err := moveFile(src, dst); err != nil {
			log.Printf("trash %s: %v", m.Rel, err)
			failed = append(failed, m.Name+": "+err.Error())
			continue
		}
		var tid int64
		a.db.QueryRow(`INSERT INTO trash (library_id, library_name, root, orig_rel_path, trash_token, name, kind, size, deleted_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, lib.ID, lib.Name, root, m.Rel, token, m.Name, m.Kind, m.Size, u.Name).Scan(&tid)
		if th := findThumb(a.cfg.DataDir, id); th != "" && tid > 0 {
			moveFile(th, trashThumbPath(a.cfg.DataDir, tid))
		}
		removeThumb(a.cfg.DataDir, id)
		a.db.Exec(`DELETE FROM media WHERE id=$1`, id)
		touched[lib.ID] = true
		moved++
	}
	for libID := range touched {
		if lib := a.libByID(libID); lib != nil {
			go a.scanner.finalizeFolders(context.Background(), lib)
		}
	}
	writeJSON(w, 200, map[string]any{"moved": moved, "failed": failed})
}

// POST /api/v1/folders/delete {ids} (admin): albums go to the Bin whole, with everything inside.
// The Bin keeps one entry per album; restoring it puts the folder back and indexes it again.
func (a *App) handleFolderDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	var locs []*folderLoc
	for _, id := range body.IDs {
		loc, err := a.folderLocation(id)
		if err != nil || loc.isRoot {
			continue
		}
		locs = append(locs, loc)
	}
	moved := 0
	var failed []string
	touched := map[int]*Library{}
	for _, loc := range locs {
		nested := false
		for _, o := range locs {
			if o.id != loc.id && o.libID == loc.libID && o.pathID == loc.pathID && strings.HasPrefix(loc.rel, o.rel+"/") {
				nested = true // goes with its parent
			}
		}
		lib := a.libByID(loc.libID)
		if nested || lib == nil || !canSee(u, lib) {
			continue
		}
		name := path.Base(loc.rel)
		if a.tasks.LibraryBusy(lib.ID) {
			failed = append(failed, name+": a tool is changing files in that library; try again when it finishes")
			continue
		}
		subtree := `library_id=$1 AND path_id=$2 AND (rel_path=$3 OR left(rel_path, length($3)+1) = $3 || '/')`
		var size, count int64
		var cover sql.NullInt64
		a.db.QueryRow(`SELECT COALESCE(sum(size),0), count(*) FROM media WHERE `+subtree, lib.ID, loc.pathID, loc.rel).Scan(&size, &count)
		a.db.QueryRow(`SELECT cover_media_id FROM folders WHERE id=$1`, loc.id).Scan(&cover)
		tid, err := a.trashFile(lib, loc.pathID, loc.rel, name, "album", size, u.Name)
		if err != nil {
			failed = append(failed, name+": "+err.Error())
			continue
		}
		a.db.Exec(`UPDATE trash SET items=$2 WHERE id=$1`, tid, count)
		if cover.Valid {
			if th := findThumb(a.cfg.DataDir, cover.Int64); th != "" {
				copyFile(th, trashThumbPath(a.cfg.DataDir, tid))
			}
		}
		if rows, err := a.db.Query(`SELECT id FROM media WHERE `+subtree, lib.ID, loc.pathID, loc.rel); err == nil {
			for rows.Next() {
				var id int64
				rows.Scan(&id)
				removeThumb(a.cfg.DataDir, id)
			}
			rows.Close()
		}
		a.db.Exec(`DELETE FROM media WHERE `+subtree, lib.ID, loc.pathID, loc.rel)
		a.db.Exec(`DELETE FROM folders WHERE `+subtree, lib.ID, loc.pathID, loc.rel)
		touched[lib.ID] = lib
		moved++
	}
	for _, lib := range touched {
		go a.scanner.finalizeFolders(context.Background(), lib)
	}
	writeJSON(w, 200, map[string]any{"moved": moved, "failed": failed})
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func (a *App) handleTrashList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_ = u
	rows, err := a.db.Query(`SELECT id, library_name, orig_rel_path, name, kind, size, deleted_by, deleted_at, items FROM trash
		ORDER BY deleted_at DESC LIMIT 2000`)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, size, items int64
		var libName, rel, name, kind, by string
		var at time.Time
		rows.Scan(&id, &libName, &rel, &name, &kind, &size, &by, &at, &items)
		left := a.cfg.TrashDays - int(time.Since(at).Hours()/24)
		if left < 0 {
			left = 0
		}
		_, terr := os.Stat(trashThumbPath(a.cfg.DataDir, id))
		out = append(out, map[string]any{"id": id, "library": libName, "path": "/" + path.Dir(rel), "name": name, "kind": kind,
			"size": size, "deleted_by": by, "deleted_at": at, "days_left": left, "thumb": terr == nil, "items": items})
	}
	writeJSON(w, 200, out)
}

func (a *App) handleTrashThumb(w http.ResponseWriter, r *http.Request) {
	p := trashThumbPath(a.cfg.DataDir, pathID(r, "id"))
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	w.Header().Set("Content-Type", http.DetectContentType(head[:n]))
	f.Seek(0, 0)
	io.Copy(w, f)
}

type trashRow struct {
	id    int64
	lib   *Library // may be nil when the library was deleted
	root  string
	rel   string
	token string
}

func (a *App) trashRows(ids []int64, all bool) []trashRow {
	q := `SELECT id, COALESCE(library_id, 0), root, orig_rel_path, trash_token FROM trash WHERE id = ANY($1)`
	args := []any{pq.Array(ids)}
	if all {
		q = `SELECT id, COALESCE(library_id, 0), root, orig_rel_path, trash_token FROM trash`
		args = nil
	}
	rows, err := a.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []trashRow
	for rows.Next() {
		var t trashRow
		var libID int
		rows.Scan(&t.id, &libID, &t.root, &t.rel, &t.token)
		t.lib = a.libByID(libID)
		out = append(out, t)
	}
	return out
}

func (a *App) handleTrashRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	restored := 0
	var failed []string
	type key struct {
		lib    *Library
		pathID int64
		dir    string
		tree   bool // an album: index it with everything below
	}
	dirs := map[key]bool{}
	kinds := map[int64]string{}
	if rows, err := a.db.Query(`SELECT id, kind FROM trash WHERE id = ANY($1)`, pq.Array(body.IDs)); err == nil {
		for rows.Next() {
			var id int64
			var k string
			rows.Scan(&id, &k)
			kinds[id] = k
		}
		rows.Close()
	}
	for _, t := range a.trashRows(body.IDs, false) {
		var pathID int64
		if t.lib != nil {
			for _, p := range t.lib.Paths {
				if p.Path == t.root {
					pathID = p.ID
				}
			}
		}
		if pathID == 0 {
			failed = append(failed, path.Base(t.rel)+": its library folder no longer exists")
			continue
		}
		src := filepath.Join(t.root, ".trash", t.token, filepath.FromSlash(t.rel))
		dst := filepath.Join(t.root, filepath.FromSlash(t.rel))
		if _, err := os.Stat(dst); err == nil {
			failed = append(failed, path.Base(t.rel)+": a file with that name already exists")
			continue
		}
		if err := moveFile(src, dst); err != nil {
			failed = append(failed, path.Base(t.rel)+": "+err.Error())
			continue
		}
		os.RemoveAll(filepath.Join(t.root, ".trash", t.token))
		os.Remove(trashThumbPath(a.cfg.DataDir, t.id))
		a.db.Exec(`DELETE FROM trash WHERE id=$1`, t.id)
		if kinds[t.id] == "album" {
			dirs[key{t.lib, pathID, t.rel, true}] = true
			restored++
			continue
		}
		d := path.Dir(t.rel)
		if d == "." {
			d = ""
		}
		dirs[key{t.lib, pathID, d, false}] = true
		restored++
	}
	go func() {
		for k := range dirs {
			refresh := a.scanner.RefreshFolder
			if k.tree {
				refresh = a.scanner.RefreshTree
			}
			if err := refresh(k.lib, k.pathID, k.dir); err != nil {
				log.Printf("refresh after restore: %v", err)
			}
		}
	}()
	writeJSON(w, 200, map[string]any{"restored": restored, "failed": failed})
}

func (a *App) handleTrashEmpty(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	n := a.purge(a.trashRows(body.IDs, body.All))
	writeJSON(w, 200, map[string]any{"removed": n})
}

func (a *App) purge(rows []trashRow) int {
	n := 0
	for _, t := range rows {
		if err := os.RemoveAll(filepath.Join(t.root, ".trash", t.token)); err != nil {
			log.Printf("purge %s: %v", t.rel, err)
			continue
		}
		os.Remove(trashThumbPath(a.cfg.DataDir, t.id))
		a.db.Exec(`DELETE FROM trash WHERE id=$1`, t.id)
		n++
	}
	return n
}

// purgeLoop permanently removes trash older than TRASH_DAYS, hourly.
func (a *App) purgeLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		rows, err := a.db.Query(`SELECT id FROM trash WHERE deleted_at < now() - ($1 || ' days')::interval`, strconv.Itoa(a.cfg.TrashDays))
		if err == nil {
			var ids []int64
			for rows.Next() {
				var id int64
				rows.Scan(&id)
				ids = append(ids, id)
			}
			rows.Close()
			if len(ids) > 0 {
				log.Printf("trash: purged %d expired items", a.purge(a.trashRows(ids, false)))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
