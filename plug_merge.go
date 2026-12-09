// plug_merge.go: the "Album merger" tool. Several albums of one library become one:
//
//   - every file of the chosen albums (and, by default, of their sub-albums) moves into
//     the album you merge into; clashing names get -1, -2;
//   - that album can get a new name;
//   - emptied folders are removed afterwards;
//   - optionally the merged files are optimised in the same task (Photo / Video optimiser).
//
// Moves run first, then the optimise steps, which expect each file at its new path.
// Undo goes backwards: originals come back from the Bin, then files move home.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type albumMerger struct{}

func (albumMerger) Info() PluginInfo {
	return PluginInfo{
		ID: "album-merge", Name: "Album merger", Version: "1.0", Source: "builtin", Scope: "albums",
		Description: "Merges several albums into one, then optimises the photos and videos if you want. Emptied folders are removed. Everything can be undone.",
		Params: []PluginParam{
			{Key: "name", Label: "New name for the merged album", Type: "text", Default: "",
				Help: "Leave empty to keep its name."},
			{Key: "sub_albums", Label: "Also merge their sub-albums", Type: "bool", Default: true},
			{Key: "duplicates", Label: "Remove exact duplicates", Type: "bool", Default: false,
				Help: "Files with the same content, whatever their names. One copy is kept (first the one already in the album you merge into); the others go to the Bin."},
			{Key: "photos", Label: "Optimise photos", Type: "bool", Default: true},
			{Key: "max_px", Label: "Largest photo side (px)", Type: "int", Default: 3840},
			{Key: "max_kb", Label: "Largest file size (KB)", Type: "int", Default: 300,
				Help: "0 = no limit. Bigger photos get a lower JPEG quality (not under 70) and, if that is not enough, fewer pixels, until they fit."},
			{Key: "videos", Label: "Optimise videos", Type: "bool", Default: true},
			{Key: "video_height", Label: "Video size", Type: "select", Default: "1080", Options: []string{"1080", "720"},
				Help: "The shorter side of the picture (1080 = Full HD, also for portrait videos)."},
			{Key: "video_mbps", Label: "Largest video bitrate (Mbps)", Type: "text", Default: "15"},
		},
	}
}

// paramIDs reads a list of ids from the task settings (JSON numbers or strings).
func paramIDs(p map[string]any, k string) []int64 {
	var out []int64
	seen := map[int64]bool{}
	if list, ok := p[k].([]any); ok {
		for _, v := range list {
			id := paramInt(map[string]any{"v": v}, "v")
			if id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

func (albumMerger) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	ids := paramIDs(p.Params, "albums")
	if p.Folder == nil || p.Folder.isRoot {
		return nil, fmt.Errorf("choose the album to merge into")
	}
	target := p.Folder
	hasTarget := false
	for _, id := range ids {
		hasTarget = hasTarget || id == target.id
	}
	if !hasTarget {
		ids = append([]int64{target.id}, ids...)
	}
	if len(ids) < 2 {
		return nil, fmt.Errorf("choose at least two albums")
	}
	var locs []*folderLoc
	for _, id := range ids {
		loc, err := p.App.folderLocation(id)
		if err != nil || loc.libID != p.Lib.ID || loc.isRoot {
			return nil, fmt.Errorf("album %d is not in %s", id, p.Lib.Name)
		}
		locs = append(locs, loc)
	}
	subs := p.Bool("sub_albums")
	var acts []*Action

	// 1) the merged album's new name
	targetRel := target.rel
	newTargetRel := targetRel
	if name := strings.TrimSpace(p.Str("name")); name != "" && name != path.Base(targetRel) {
		if !validFileName(name) {
			return nil, fmt.Errorf("%q can't be used as an album name", name)
		}
		parent := path.Dir(targetRel)
		if parent == "." {
			parent = ""
		}
		newTargetRel = path.Join(parent, name)
		dst := filepath.Join(p.Lib.Root(target.pathID), filepath.FromSlash(newTargetRel))
		src := filepath.Join(p.Lib.Root(target.pathID), filepath.FromSlash(targetRel))
		if exists(dst) && !sameFile(src, dst) {
			return nil, fmt.Errorf("an album named %s is already there; pick another name", name)
		}
		acts = append(acts, &Action{Kind: actRenameFolder, FolderID: target.id, Before: targetRel, After: newTargetRel,
			Params: map[string]any{"name": name}})
	}
	// where a path ends up once the album is renamed
	afterRename := func(pathID int64, rel string) string {
		if pathID != target.pathID || newTargetRel == targetRel {
			return rel
		}
		if rel == targetRel {
			return newTargetRel
		}
		if strings.HasPrefix(rel, targetRel+"/") {
			return newTargetRel + rel[len(targetRel):]
		}
		return rel
	}

	// 2) the files of every chosen album (deduplicated: albums may sit inside each other)
	type item struct {
		m     scopeMedia
		order int
	}
	var items []item
	seen := map[int64]bool{}
	for i, loc := range locs {
		q := `SELECT id, folder_id, path_id, rel_path, name, kind, vcodec, acodec, width, height, duration, size, mtime, bitrate
			FROM media WHERE library_id=$1 AND thumb_state <> 2 AND `
		args := []any{p.Lib.ID, loc.id}
		if subs {
			q += `path_id=$3 AND (folder_id=$2 OR left(rel_path, length($4)+1) = $4 || '/')`
			args = append(args, loc.pathID, loc.rel)
		} else {
			q += `folder_id=$2`
		}
		rows, err := p.App.db.QueryContext(ctx, q+` ORDER BY rel_path`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m scopeMedia
			if err := rows.Scan(&m.ID, &m.FolderID, &m.PathID, &m.Rel, &m.Name, &m.Kind, &m.VCodec, &m.ACod, &m.Width, &m.Height, &m.Duration, &m.Size, &m.Mtime, &m.Bitrate); err != nil {
				rows.Close()
				return nil, err
			}
			if seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			m.Abs = filepath.Join(p.Lib.Root(m.PathID), filepath.FromSlash(m.Rel))
			items = append(items, item{m, i})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	// Files already in the album keep their names; the others follow in album order.
	sort.SliceStable(items, func(i, j int) bool {
		ai, aj := items[i].m.FolderID == target.id, items[j].m.FolderID == target.id
		if ai != aj {
			return ai
		}
		if items[i].order != items[j].order {
			return items[i].order < items[j].order
		}
		return items[i].m.Rel < items[j].m.Rel
	})

	// Names already used in the album folder on disk (also files Phos doesn't index).
	taken := map[string]bool{}
	if ents, err := os.ReadDir(filepath.Join(p.Lib.Root(target.pathID), filepath.FromSlash(targetRel))); err == nil {
		for _, e := range ents {
			taken[strings.ToLower(e.Name())] = true
		}
	}
	rename := func(want string) string {
		ext := path.Ext(want)
		return uniqueIn(taken, strings.TrimSuffix(want, ext), ext)
	}

	// Exact duplicates: same size, then the same first and last MiB, then the same SHA-256
	// of the whole file. The first one in the order above stays; the others go to the Bin.
	dupOf := map[int64]scopeMedia{}
	if p.Bool("duplicates") || p.Str("duplicates") == "bin" {
		bySize := map[int64][]scopeMedia{}
		for _, it := range items {
			if it.m.Size > 0 {
				bySize[it.m.Size] = append(bySize[it.m.Size], it.m)
			}
		}
		checked := 0
		for _, group := range bySize {
			if len(group) < 2 {
				continue
			}
			// Quick look first: the first and last MiB. Same-size files that differ there
			// are not duplicates, and are never read further.
			bySample := map[string][]scopeMedia{}
			var order []string
			for _, m := range group { // group keeps the items' order
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				sh, err := sampleHash(m.Abs, m.Size)
				checked++
				if checked%50 == 0 {
					p.Progress(checked, len(items))
				}
				if err != nil {
					continue
				}
				if _, ok := bySample[sh]; !ok {
					order = append(order, sh)
				}
				bySample[sh] = append(bySample[sh], m)
			}
			// Only files that also match there are read whole, to be certain.
			for _, sh := range order {
				cands := bySample[sh]
				if len(cands) < 2 {
					continue
				}
				first := map[string]scopeMedia{}
				for _, m := range cands {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					h, err := fileSHA256(m.Abs)
					if err != nil {
						continue
					}
					if keep, ok := first[h]; ok {
						dupOf[m.ID] = keep
					} else {
						first[h] = m
					}
				}
			}
		}
	}

	o := readOptSettings(p)
	o.quality, o.convert, o.allVideos = 90, true, false
	var opt []*Action
	moved := 0
	// where a kept file ends up, for the preview of its duplicates
	keptAt := map[int64]string{}
	for i, it := range items {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if i%200 == 0 {
			p.Progress(i, len(items))
		}
		m := it.m
		if keep, ok := dupOf[m.ID]; ok {
			where := keptAt[keep.ID]
			if where == "" {
				where = keep.Rel
			}
			acts = append(acts, &Action{Kind: actTrashMedia, MediaID: m.ID, Before: m.Rel, After: "= " + where,
				Params:     map[string]any{"reason": "duplicate", "_expect_rel": afterRename(m.PathID, m.Rel)},
				SizeBefore: m.Size, SizeAfter: 0})
			continue
		}
		final := m // where the file will be once merged
		var mv *Action
		if m.FolderID != target.id {
			final.Name = rename(m.Name)
			final.Rel = path.Join(newTargetRel, final.Name)
			final.PathID = target.pathID
			mv = &Action{Kind: actMoveMedia, MediaID: m.ID, Before: m.Rel, After: final.Rel,
				Params:     map[string]any{"folder_id": target.id, "name": final.Name, "_expect_rel": afterRename(m.PathID, m.Rel)},
				SizeBefore: m.Size, SizeAfter: m.Size}
			acts = append(acts, mv)
			moved++
		} else {
			final.Rel = afterRename(m.PathID, m.Rel)
		}
		keptAt[m.ID] = final.Rel
		var a *Action
		if m.Kind == "photo" && p.Bool("photos") {
			a = photoAction(final, o, rename)
		}
		if m.Kind == "video" && p.Bool("videos") {
			a = videoAction(final, o, rename)
		}
		if a != nil {
			a.Params["_expect_rel"] = final.Rel
			opt = append(opt, a)
			if mv != nil { // count the file's size once, on the optimise step
				mv.SizeBefore, mv.SizeAfter = 0, 0
			}
		}
	}
	p.Progress(len(items), len(items))
	if moved == 0 && len(acts) == 0 && len(opt) == 0 {
		return nil, nil
	}
	return append(acts, opt...), nil
}

// fileSHA256 hashes a whole file (used to find exact duplicates).
func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
