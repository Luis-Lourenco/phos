// edit.go: changes made from the app: move files between albums and write .info files.

package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

// ---------- album list (for the "Move to…" picker) ----------

// GET /api/v1/libraries/{id}/folders: every non-empty album of a library with its full path.
func (a *App) handleLibraryFolders(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	lib := a.libByID(int(pathID(r, "id")))
	if lib == nil || !canSee(u, lib) {
		jsonErr(w, 404, "library not found")
		return
	}
	rows, err := a.db.Query(`SELECT id, parent_id, name, title, path_id, total_count FROM folders WHERE library_id=$1`, lib.ID)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	type f struct {
		id, parent int64
		hasParent  bool
		name       string
		count      int
		root       bool
	}
	all := map[int64]*f{}
	for rows.Next() {
		x := &f{}
		var parent sql.NullInt64
		var title string
		var pid int64
		rows.Scan(&x.id, &parent, &x.name, &title, &pid, &x.count)
		if title != "" {
			x.name = title
		}
		x.parent, x.hasParent = parent.Int64, parent.Valid
		x.root = !parent.Valid && pid == 0
		if x.root {
			x.name = lib.Name
		}
		all[x.id] = x
	}
	rows.Close()
	var full func(x *f, depth int) string
	full = func(x *f, depth int) string {
		if depth > 64 || !x.hasParent {
			return x.name
		}
		if p, ok := all[x.parent]; ok {
			return full(p, depth+1) + " / " + x.name
		}
		return x.name
	}
	out := []map[string]any{}
	for _, x := range all {
		out = append(out, map[string]any{"id": x.id, "name": x.name, "path": full(x, 0), "count": x.count, "root": x.root})
	}
	writeJSON(w, 200, out)
}

// ---------- move files to another album ----------

type folderLoc struct {
	id      int64
	libID   int
	pathID  int64
	rel     string
	isRoot  bool
	libName string
}

func (a *App) folderLocation(id int64) (*folderLoc, error) {
	l := &folderLoc{id: id}
	var parent sql.NullInt64
	err := a.db.QueryRow(`SELECT library_id, path_id, rel_path, parent_id FROM folders WHERE id=$1`, id).Scan(&l.libID, &l.pathID, &l.rel, &parent)
	if err != nil {
		return nil, err
	}
	l.isRoot = l.pathID == 0 && l.rel == "" && !parent.Valid
	return l, nil
}

// POST /api/v1/media/move {ids, folder_id} (admin): moves files on disk into another album of the same library.
func (a *App) handleMove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs      []int64 `json:"ids"`
		FolderID int64   `json:"folder_id"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 || body.FolderID == 0 {
		jsonErr(w, 400, "ids and folder_id required")
		return
	}
	dest, err := a.folderLocation(body.FolderID)
	if err != nil {
		jsonErr(w, 404, "album not found")
		return
	}
	lib := a.libByID(dest.libID)
	if lib == nil || !canSee(currentUser(r), lib) {
		jsonErr(w, 404, "album not found")
		return
	}
	moved := 0
	var failed []string
	fromLibs := map[int]*Library{}
	for _, id := range body.IDs {
		m, mlib, ok := a.loadMedia(r, id)
		if !ok {
			continue
		}
		if m.FolderID == dest.id {
			continue
		}
		if a.tasks.LibraryBusy(mlib.ID) || a.tasks.LibraryBusy(lib.ID) {
			failed = append(failed, m.Name+": a tool is changing files in that library; try again when it finishes")
			continue
		}
		// The library root merges several folders: keep the file on its own disk folder
		// (another library's root: its first folder).
		destPathID := dest.pathID
		if dest.isRoot {
			destPathID = m.PathID
			if mlib.ID != lib.ID && len(lib.Paths) > 0 {
				destPathID = lib.Paths[0].ID
			}
		}
		destRoot := lib.Root(destPathID)
		if destRoot == "" {
			failed = append(failed, m.Name+": destination folder is not available")
			continue
		}
		newRel := path.Join(dest.rel, m.Name)
		src := filepath.Join(mlib.Root(m.PathID), filepath.FromSlash(m.Rel))
		dst := filepath.Join(destRoot, filepath.FromSlash(newRel))
		if _, err := os.Stat(dst); err == nil {
			failed = append(failed, m.Name+": a file with that name is already there")
			continue
		}
		if err := moveFile(src, dst); err != nil {
			failed = append(failed, m.Name+": "+err.Error())
			continue
		}
		if _, err := a.db.Exec(`UPDATE media SET folder_id=$2, path_id=$3, rel_path=$4, library_id=$5 WHERE id=$1`, id, dest.id, destPathID, newRel, lib.ID); err != nil {
			moveFile(dst, src) // undo on database error
			failed = append(failed, m.Name+": "+err.Error())
			continue
		}
		fromLibs[mlib.ID] = mlib
		moved++
	}
	if moved > 0 {
		go func() {
			a.scanner.finalizeFolders(context.Background(), lib)
			for _, l := range fromLibs {
				if l.ID != lib.ID {
					a.scanner.finalizeFolders(context.Background(), l)
				}
			}
		}()
	}
	writeJSON(w, 200, map[string]any{"moved": moved, "failed": failed})
}

// ---------- album .info (alternative name and details) ----------

func writeFolderInfo(p string, fi *FolderInfo) error {
	q := func(s string) string {
		if s == "" || strings.ContainsAny(s, ":#[]{},&*!|>'\"%@`") || strings.TrimSpace(s) != s {
			return strconv.Quote(s)
		}
		return s
	}
	list := func(xs []string) string {
		parts := make([]string, 0, len(xs))
		for _, x := range xs {
			if x = strings.TrimSpace(x); x != "" {
				parts = append(parts, q(x))
			}
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	var b strings.Builder
	b.WriteString("# Album details for Phos (edited in the app)\n")
	if fi.Title != "" {
		b.WriteString("title: " + q(fi.Title) + "\n")
	}
	if fi.Year > 0 {
		b.WriteString("year: " + strconv.Itoa(fi.Year) + "\n")
	}
	if fi.Location != "" {
		b.WriteString("location: " + q(fi.Location) + "\n")
	}
	if len(fi.Tags) > 0 {
		b.WriteString("tags: " + list(fi.Tags) + "\n")
	}
	if fi.Cover != "" {
		b.WriteString("cover: " + q(fi.Cover) + "\n")
	}
	if fi.Description != "" {
		b.WriteString("description: " + q(strings.ReplaceAll(fi.Description, "\n", " ")) + "\n")
	}
	if fi.Skip {
		b.WriteString("skip: true\n")
	}
	if len(fi.SkipDirs) > 0 {
		b.WriteString("skip_dirs: " + list(fi.SkipDirs) + "\n")
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// PUT /api/v1/folders/{id}/info {title, year, location, tags, description} (admin)
func (a *App) handleFolderInfo(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	loc, err := a.folderLocation(id)
	if err != nil {
		jsonErr(w, 404, "album not found")
		return
	}
	lib := a.libByID(loc.libID)
	if lib == nil || len(lib.Paths) == 0 {
		jsonErr(w, 404, "album not found")
		return
	}
	var body struct {
		Title       string   `json:"title"`
		Year        int      `json:"year"`
		Location    string   `json:"location"`
		Tags        []string `json:"tags"`
		Description string   `json:"description"`
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if body.Year != 0 && (body.Year < 1800 || body.Year > 2200) {
		jsonErr(w, 400, "year looks wrong")
		return
	}
	root := lib.Root(loc.pathID)
	if loc.isRoot {
		root = lib.Paths[0].Path
	}
	dir := filepath.Join(root, filepath.FromSlash(loc.rel))
	infoPath := filepath.Join(dir, ".info")
	fi := &FolderInfo{Tags: []string{}}
	if old, err := readFolderInfo(infoPath); err == nil {
		fi = old // keep cover, skip and skip_dirs
	}
	fi.Title = strings.TrimSpace(body.Title)
	fi.Year = body.Year
	fi.Location = strings.TrimSpace(body.Location)
	fi.Description = strings.TrimSpace(body.Description)
	fi.Tags = []string{}
	for _, t := range body.Tags {
		if t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#")); t != "" {
			fi.Tags = append(fi.Tags, t)
		}
	}
	if err := writeFolderInfo(infoPath, fi); err != nil {
		jsonErr(w, 500, fmt.Sprintf("could not write %s: %v (is the media folder writable?)", infoPath, err))
		return
	}
	var year any
	if fi.Year > 0 {
		year = fi.Year
	}
	a.db.Exec(`UPDATE folders SET title=$2, year=$3, location=$4, tags=$5, description=$6 WHERE id=$1`,
		id, fi.Title, year, fi.Location, pq.Array(fi.Tags), fi.Description)
	writeJSON(w, 200, map[string]any{"ok": true})
}
