// plug_move.go: the "Album mover". Moves albums (with everything inside them) into
// another album, or to the top level of a library, also a different library.
//
// It is started from the album selection bar (Move), not from the Tools page, and runs
// as a normal task: preview in the task, Undo puts every album back.
// The Phos ids of albums and files stay the same, so favourites, playlists and
// collections keep pointing at them.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const actMoveFolder = "move_folder" // params: dest_library, dest_folder, name

type albumMover struct{}

func (albumMover) Info() PluginInfo {
	return PluginInfo{
		ID: "album-move", Name: "Album mover", Version: "1.0", Source: "builtin", Scope: "albums", Unlisted: true,
		Description: "Moves albums, with their sub-albums, into another album or library.",
	}
}

// destPath picks the disk folder an album lands in: the album's own, or the library's first folder.
func destPath(lib *Library, dest *folderLoc) int64 {
	if !dest.isRoot {
		return dest.pathID
	}
	if len(lib.Paths) > 0 {
		return lib.Paths[0].ID
	}
	return 0
}

func (albumMover) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	ids := paramIDs(p.Params, "albums")
	if len(ids) == 0 {
		return nil, fmt.Errorf("choose the albums to move")
	}
	dest, err := p.App.folderLocation(paramInt(p.Params, "dest_folder"))
	if err != nil {
		return nil, fmt.Errorf("the destination is gone")
	}
	dlib := p.App.libByID(dest.libID)
	if dlib == nil {
		return nil, fmt.Errorf("the destination library is gone")
	}
	dPath := destPath(dlib, dest)
	if dlib.Root(dPath) == "" {
		return nil, fmt.Errorf("the destination library has no folder on disk")
	}
	var locs []*folderLoc
	for _, id := range ids {
		loc, err := p.App.folderLocation(id)
		if err != nil || loc.libID != p.Lib.ID || loc.isRoot {
			return nil, fmt.Errorf("album %d is not in %s", id, p.Lib.Name)
		}
		locs = append(locs, loc)
	}
	inside := func(rel, parent string) bool { return rel == parent || strings.HasPrefix(rel, parent+"/") }
	// An album inside another chosen album travels with it.
	var top []*folderLoc
	for _, a := range locs {
		nested := false
		for _, b := range locs {
			if a.id != b.id && a.pathID == b.pathID && strings.HasPrefix(a.rel, b.rel+"/") {
				nested = true
			}
		}
		if !nested {
			top = append(top, a)
		}
	}
	taken := map[string]bool{}
	if ents, err := os.ReadDir(filepath.Join(dlib.Root(dPath), filepath.FromSlash(dest.rel))); err == nil {
		for _, e := range ents {
			taken[strings.ToLower(e.Name())] = true
		}
	}
	var acts []*Action
	for _, a := range top {
		if dest.libID == a.libID && dPath == a.pathID && !dest.isRoot && inside(dest.rel, a.rel) {
			return nil, fmt.Errorf("an album can't go inside itself (%s)", a.rel)
		}
		parent := path.Dir(a.rel)
		if parent == "." {
			parent = ""
		}
		if dest.libID == a.libID && dPath == a.pathID && parent == dest.rel {
			continue // already there
		}
		name := uniqueIn(taken, path.Base(a.rel), "")
		var size int64
		p.App.db.QueryRowContext(ctx, `SELECT COALESCE(sum(size),0) FROM media WHERE library_id=$1 AND path_id=$2 AND left(rel_path, length($3)+1) = $3 || '/'`,
			a.libID, a.pathID, a.rel).Scan(&size)
		acts = append(acts, &Action{Kind: actMoveFolder, FolderID: a.id,
			Before: p.Lib.Name + " / " + a.rel, After: dlib.Name + " / " + path.Join(dest.rel, name),
			Params:     map[string]any{"dest_library": dlib.ID, "dest_folder": dest.id, "name": name},
			SizeBefore: size, SizeAfter: size})
	}
	return acts, nil
}

// ---------- applying and undoing ----------

type folderPlace struct {
	libID    int
	pathID   int64
	rel      string
	parentID int64
}

func (r *TaskRunner) folderPlace(id int64) (*folderPlace, error) {
	fp := &folderPlace{}
	err := r.a.db.QueryRow(`SELECT library_id, path_id, rel_path, COALESCE(parent_id,0) FROM folders WHERE id=$1`, id).Scan(&fp.libID, &fp.pathID, &fp.rel, &fp.parentID)
	return fp, err
}

// holdLibrary keeps scans and other tasks away from a second library while an album moves into it.
func (r *TaskRunner) holdLibrary(ctx context.Context, lib *Library) (release func(), err error) {
	for r.a.scanner.Busy(lib.Slug) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	r.mu.Lock()
	if r.busy[lib.ID] {
		r.mu.Unlock()
		return func() {}, nil // the task's own library (already held)
	}
	r.busy[lib.ID] = true
	r.mu.Unlock()
	return func() { r.mu.Lock(); delete(r.busy, lib.ID); r.mu.Unlock() }, nil
}

// moveFolderTo moves an album folder on disk and in the index (same ids).
func (r *TaskRunner) moveFolderTo(ctx context.Context, id int64, from *folderPlace, to *folderPlace) error {
	slib, dlib := r.a.libByID(from.libID), r.a.libByID(to.libID)
	if slib == nil || dlib == nil {
		return fmt.Errorf("library not found")
	}
	if dlib.ID != slib.ID {
		// Hold the other library too (the task already holds its own).
		for _, l := range []*Library{slib, dlib} {
			release, err := r.holdLibrary(ctx, l)
			if err != nil {
				return err
			}
			defer release()
		}
	}
	src := filepath.Join(slib.Root(from.pathID), filepath.FromSlash(from.rel))
	dst := filepath.Join(dlib.Root(to.pathID), filepath.FromSlash(to.rel))
	if slib.Root(from.pathID) == "" || dlib.Root(to.pathID) == "" {
		return fmt.Errorf("a library folder is not available")
	}
	if exists(dst) && !sameFile(src, dst) {
		return fmt.Errorf("an album named %s is already there", path.Base(to.rel))
	}
	if err := moveDir(ctx, src, dst); err != nil {
		return err
	}
	name := path.Base(to.rel)
	tx, err := r.a.db.Begin()
	if err == nil {
		_, err = tx.Exec(`UPDATE folders SET library_id=$1, path_id=$2, rel_path = $3 || substr(rel_path, length($6)+1)
			WHERE library_id=$4 AND path_id=$5 AND (rel_path=$6 OR left(rel_path, length($6)+1) = $6 || '/')`,
			to.libID, to.pathID, to.rel, from.libID, from.pathID, from.rel)
		if err == nil {
			_, err = tx.Exec(`UPDATE folders SET parent_id=$2, name=$3, sort_name=$4 WHERE id=$1`, id, to.parentID, name, strings.ToLower(name))
		}
		if err == nil {
			_, err = tx.Exec(`UPDATE media SET library_id=$1, path_id=$2, rel_path = $3 || substr(rel_path, length($6)+1)
				WHERE library_id=$4 AND path_id=$5 AND left(rel_path, length($6)+1) = $6 || '/'`,
				to.libID, to.pathID, to.rel, from.libID, from.pathID, from.rel)
		}
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
	}
	if err != nil {
		moveDir(context.Background(), dst, src) // put it back on disk
		return err
	}
	return nil
}

func (r *TaskRunner) applyMoveFolder(ctx context.Context, a *actRow) error {
	from, err := r.folderPlace(a.FolderID)
	if err != nil {
		return fmt.Errorf("%w: the album is gone", errSkip)
	}
	if want, ok := a.Params["_rel"]; ok && fmt.Sprint(want) != from.rel {
		return errStale
	}
	dest, err := r.a.folderLocation(paramInt(a.Params, "dest_folder"))
	if err != nil {
		return fmt.Errorf("%w: the destination is gone", errSkip)
	}
	dlib := r.a.libByID(dest.libID)
	name := paramStr(a.Params, "name")
	if dlib == nil || !validFileName(name) {
		return fmt.Errorf("bad destination")
	}
	to := &folderPlace{libID: dlib.ID, pathID: destPath(dlib, dest), rel: path.Join(dest.rel, name), parentID: dest.id}
	if err := r.moveFolderTo(ctx, a.FolderID, from, to); err != nil {
		return err
	}
	a.Undo = map[string]any{"library": from.libID, "path_id": from.pathID, "rel": from.rel, "parent_id": from.parentID}
	return nil
}

func (r *TaskRunner) undoMoveFolder(a *actRow) error {
	cur, err := r.folderPlace(a.FolderID)
	if err != nil {
		return fmt.Errorf("the album is gone")
	}
	back := &folderPlace{libID: int(paramInt(a.Undo, "library")), pathID: paramInt(a.Undo, "path_id"), rel: paramStr(a.Undo, "rel"), parentID: paramInt(a.Undo, "parent_id")}
	if back.rel == "" || back.libID == 0 {
		return fmt.Errorf("no undo information")
	}
	return r.moveFolderTo(context.Background(), a.FolderID, cur, back)
}

// movedLibraries lists the other libraries a task's album moves touched (for refreshing counts).
func movedLibraries(acts []*actRow) []int {
	seen := map[int]bool{}
	var out []int
	for _, a := range acts {
		if a.Kind != actMoveFolder {
			continue
		}
		for _, id := range []int{int(paramInt(a.Params, "dest_library")), int(paramInt(a.Undo, "library"))} {
			if id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// moveDir renames a folder; across disks it copies everything, then removes the original.
func moveDir(ctx context.Context, src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	var le *os.LinkError
	if !errors.As(err, &le) || !errors.Is(le.Err, syscall.EXDEV) {
		return err
	}
	tmp := dst + ".phos-moving"
	os.RemoveAll(tmp)
	if err := copyTree(ctx, src, tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(ctx context.Context, src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		switch {
		case fi.IsDir():
			return os.MkdirAll(target, fi.Mode().Perm()|0o700)
		case fi.Mode().IsRegular():
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
			if err != nil {
				return err
			}
			n, err := io.Copy(out, in)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err == nil && n != fi.Size() {
				err = fmt.Errorf("copy of %s is incomplete", rel)
			}
			if err != nil {
				return err
			}
			return os.Chtimes(target, fi.ModTime(), fi.ModTime())
		}
		return nil // links and special files are left out
	})
}
