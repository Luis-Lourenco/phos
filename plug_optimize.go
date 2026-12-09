// plug_optimize.go: the "Photo optimiser" and "Video optimiser" tools, modelled on the
// normalizer's media step.
//
//   - Photos larger than MAX px are scaled down (JPEG keeps its EXIF, orientation applied).
//   - WebP and BMP become JPEG.
//   - Videos become H.264 + AAC MP4 at 1080p (at most 15 Mbps) when needed. GPU first, then
//     CPU-decode + GPU-encode, then x264, then a "safe" x264 mode. HDR is tone-mapped.
//   - Every result is checked (plays, full length, upright, right size) before it replaces
//     the original. Originals go to the Bin, so Undo puts them back.
//   - The Phos item keeps its id: favourites and playlists stay attached.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Two tools share this file: the Photo optimiser and the Video optimiser.
// "media-optimizer" (both in one, 0.10 dev builds) stays registered but hidden,
// so tasks planned with it still run, show and undo.

type photoOptimizer struct{}
type videoOptimizer struct{}
type mediaOptimizer struct{} // legacy, hidden

var photoParams = []PluginParam{
	{Key: "max_px", Label: "Largest photo side (px)", Type: "int", Default: 3840},
	{Key: "jpeg_quality", Label: "JPEG quality", Type: "int", Default: 90},
	{Key: "max_kb", Label: "Largest file size (KB)", Type: "int", Default: 300,
		Help: "0 = no limit. Bigger photos get a lower JPEG quality (not under 70) and, if that is not enough, fewer pixels, until they fit. PNG files are left alone."},
	{Key: "convert", Label: "Turn WebP and BMP into JPEG", Type: "bool", Default: true},
}

var videoParams = []PluginParam{
	{Key: "video_height", Label: "Video size", Type: "select", Default: "1080", Options: []string{"1080", "720"},
		Help: "The shorter side of the picture (1080 = Full HD, also for portrait videos)."},
	{Key: "video_mbps", Label: "Largest video bitrate (Mbps)", Type: "text", Default: "15",
		Help: "Videos above it are re-encoded. A re-encoded video never gets more than it, nor much more than it had."},
	{Key: "video_when", Label: "Which videos", Type: "select", Default: "needed", Options: []string{"needed", "all"},
		Help: "needed: not H.264/AAC MP4, bigger than the size above, or above the largest bitrate."},
}

func (photoOptimizer) Info() PluginInfo {
	return PluginInfo{
		ID: "photo-optimizer", Name: "Photo optimiser", Version: "1.0", Source: "builtin",
		Description: "Scales down very large photos (keeping their EXIF) and turns WebP/BMP into JPEG. Originals go to the Bin.",
		Params:      photoParams,
	}
}

func (videoOptimizer) Info() PluginInfo {
	return PluginInfo{
		ID: "video-optimizer", Name: "Video optimiser", Version: "1.0", Source: "builtin",
		Description: "Re-encodes videos to H.264 1080p so they play everywhere without transcoding. Uses Intel QSV when it can. Originals go to the Bin.",
		Params:      videoParams,
	}
}

func (mediaOptimizer) Info() PluginInfo {
	params := append([]PluginParam{{Key: "images", Label: "Optimise photos", Type: "bool", Default: true}}, photoParams...)
	params = append(params, PluginParam{Key: "videos", Label: "Re-encode videos", Type: "bool", Default: true})
	params = append(params, videoParams...)
	return PluginInfo{
		ID: "media-optimizer", Name: "Media optimiser", Version: "1.0", Source: "builtin", Hidden: true,
		Description: "Photo and video optimiser in one (replaced by the two separate tools).",
		Params:      params,
	}
}

func (photoOptimizer) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	return planOptimize(ctx, p, true, false)
}

func (videoOptimizer) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	return planOptimize(ctx, p, false, true)
}

func (mediaOptimizer) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	return planOptimize(ctx, p, p.Bool("images"), p.Bool("videos"))
}

// optSettings are the optimiser choices, read once per plan.
type optSettings struct {
	maxPx, quality int
	maxKB          int // 0 = no size limit
	convert        bool
	target, bitK   int
	mbps           float64
	allVideos      bool
	compatOnly     bool // only videos browsers can't play (follow-up after joining)
}

func readOptSettings(p *PlanCtx) optSettings {
	o := optSettings{maxPx: clampInt(p.Int("max_px", 3840), 640, 16000), quality: clampInt(p.Int("jpeg_quality", 90), 50, 100), maxKB: clampInt(p.Int("max_kb", 0), 0, 100000),
		convert: p.Bool("convert"), target: 1080, allVideos: p.Str("video_when") == "all", compatOnly: p.Bool("compat_only")}
	if p.Str("video_height") == "720" {
		o.target = 720
	}
	o.mbps, _ = strconv.ParseFloat(strings.ReplaceAll(p.Str("video_mbps"), ",", "."), 64)
	if o.mbps < 0.5 || o.mbps > 50 {
		o.mbps = 15
	}
	o.bitK = int(o.mbps * 1000)
	return o
}

// sameName keeps the planned name as it is (the optimisers' own runs).
func sameName(n string) string { return n }

func planOptimize(ctx context.Context, p *PlanCtx, photos, videos bool) ([]*Action, error) {
	media, err := p.Media(ctx)
	if err != nil {
		return nil, err
	}
	if ids := paramIDs(p.Params, "ids"); len(ids) > 0 { // only these files (a follow-up task)
		want := map[int64]bool{}
		for _, id := range ids {
			want[id] = true
		}
		var keep []scopeMedia
		for _, m := range media {
			if want[m.ID] {
				keep = append(keep, m)
			}
		}
		media = keep
	}
	o := readOptSettings(p)
	var acts []*Action
	for i, m := range media {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if i%100 == 0 {
			p.Progress(i, len(media))
		}
		if m.Kind == "photo" && photos {
			if a := photoAction(m, o, sameName); a != nil {
				acts = append(acts, a)
			}
		}
		if m.Kind == "video" && videos {
			if a := videoAction(m, o, sameName); a != nil {
				acts = append(acts, a)
			}
		}
	}
	p.Progress(len(media), len(media))
	return acts, nil
}

// photoAction plans one photo, or returns nil when it is fine as it is.
// m.Rel and m.Name may describe where the file will be (after a merge); m.Abs is where it is now.
// rename gets the wanted new file name and returns the one to use (for clash numbering).
func photoAction(m scopeMedia, o optSettings, rename func(string) string) *Action {
	ext := strings.ToLower(path.Ext(m.Name))
	if ext == ".gif" {
		return nil // may be animated
	}
	convert := (ext == ".webp" || ext == ".bmp") && o.convert
	w, h := imageSize(m.Abs)
	if or := fileOrientation(m.Abs); or >= 5 && or <= 8 {
		w, h = h, w // shown as it will look: upright
	}
	big := w > o.maxPx || h > o.maxPx
	isJPEG := ext == ".jpg" || ext == ".jpeg"
	heavy := o.maxKB > 0 && m.Size > int64(o.maxKB)*1024 && (isJPEG || convert)
	if !big && !convert && !heavy {
		return nil
	}
	nw, nh := fitInside(w, h, o.maxPx)
	outExt := ext
	if convert || ext == ".jpeg" {
		outExt = ".jpg"
	}
	newName := strings.TrimSuffix(m.Name, path.Ext(m.Name)) + outExt
	if newName != m.Name {
		newName = rename(newName)
	}
	est := m.Size
	if big && w > 0 {
		est = int64(float64(m.Size) * float64(nw*nh) / float64(w*h))
	}
	if convert {
		est = int64(nw*nh) / 4 // a JPEG at q90 is roughly 2 bits per pixel
	}
	if o.maxKB > 0 && est > int64(o.maxKB)*1024 {
		est = int64(o.maxKB) * 1024
	}
	var why []string
	if big {
		why = append(why, fmt.Sprintf("over %d px", o.maxPx))
	}
	if heavy {
		why = append(why, fmt.Sprintf("over %d KB", o.maxKB))
	}
	return &Action{Kind: actOptimizeImg, MediaID: m.ID,
		Before: strings.TrimSuffix(fmt.Sprintf("%s · %d×%d · %s · %s", m.Rel, w, h, strings.ToUpper(strings.TrimPrefix(ext, ".")), strings.Join(why, ", ")), " · "),
		After:  fmt.Sprintf("%s · %s · %s", path.Join(path.Dir(m.Rel), newName), afterSize(nw, nh, o.maxKB, heavy || convert), strings.ToUpper(strings.TrimPrefix(outExt, "."))),
		Params: map[string]any{"max_px": o.maxPx, "quality": o.quality, "max_kb": o.maxKB, "name": newName}, SizeBefore: m.Size, SizeAfter: est}
}

// afterSize describes the planned result: the size, and the file-size limit when it applies.
func afterSize(w, h, maxKB int, limited bool) string {
	if limited && maxKB > 0 {
		return fmt.Sprintf("up to %d×%d, ≤ %d KB", w, h, maxKB)
	}
	return fmt.Sprintf("%d×%d", w, h)
}

// videoAction plans one video, or returns nil when it doesn't need re-encoding.
func videoAction(m scopeMedia, o optSettings, rename func(string) string) *Action {
	if m.Duration <= 0 || m.VCodec == "" {
		return nil // not probed yet, or unreadable
	}
	ext := strings.ToLower(path.Ext(m.Name))
	short := m.Width
	if m.Height < short {
		short = m.Height
	}
	var why []string
	if m.VCodec != "h264" {
		why = append(why, strings.ToUpper(m.VCodec))
	}
	if short > o.target+8 && !o.compatOnly {
		why = append(why, fmt.Sprintf("%d×%d", m.Width, m.Height))
	}
	if m.Bitrate > int64(float64(o.bitK)*1000*1.1) && !o.compatOnly { // above the largest bitrate (10% slack)
		why = append(why, fmt.Sprintf("%.0f Mbps", float64(m.Bitrate)/1e6))
	}
	if ext != ".mp4" && ext != ".m4v" {
		why = append(why, strings.TrimPrefix(ext, "."))
	}
	if m.ACod != "" && m.ACod != "aac" {
		why = append(why, "audio "+m.ACod)
	}
	if len(why) == 0 && !o.allVideos {
		return nil
	}
	newName := strings.TrimSuffix(m.Name, path.Ext(m.Name)) + ".mp4"
	if newName != m.Name {
		newName = rename(newName)
	}
	target, bitK, mbps := o.target, o.bitK, o.mbps
	if !o.compatOnly && m.Bitrate > 0 {
		// The largest bitrate is a ceiling, not a goal: a video re-encoded for another reason
		// (codec, container, size) gets about what it had, never more. HEVC, VP9 and AV1 need
		// roughly 1.6× in H.264 for the same quality; H.264 and older codecs 1.2×. Shrinking
		// the picture lowers it with the pixel count. At least 2 Mbps for Full HD, less for smaller.
		f := 1.2
		switch m.VCodec {
		case "hevc", "vp9", "av1":
			f = 1.6
		}
		tw0, th0 := videoTarget(m.Width, m.Height, o.target)
		if m.Width > 0 && m.Height > 0 && tw0*th0 < m.Width*m.Height {
			f *= math.Max(0.35, float64(tw0*th0)/float64(m.Width*m.Height))
		}
		if k := int(float64(m.Bitrate) * f / 1000); k < bitK {
			bitK = k
		}
		// Floor: 2 Mbps for Full HD, less for smaller pictures (at least 400 kbps).
		floor := 400
		if tw0*th0 > 0 {
			floor = max(400, int(2000*float64(tw0*th0)/(1920*1080)))
		}
		if bitK < floor {
			bitK = min(floor, o.bitK)
		}
		mbps = float64(bitK) / 1000
	}
	if o.compatOnly { // keep the size; only the format changes, at a bitrate that fits the picture
		target = short
		if px := int(float64(o.bitK) * float64(m.Width*m.Height) / (1920 * 1080)); px < bitK {
			bitK = px
		}
		if src := int(m.Bitrate * 13 / 10 / 1000); m.Bitrate > 0 && src < bitK {
			bitK = src
		}
		if bitK < 400 {
			bitK = 400
		}
		mbps = float64(bitK) / 1000
	}
	tw, th := videoTarget(m.Width, m.Height, target)
	est := int64(float64(bitK+160) * 1000 / 8 * m.Duration)
	if est > m.Size && len(why) > 0 {
		est = m.Size
	}
	before := fmt.Sprintf("%s · %s · %d×%d · %s", m.Rel, strings.ToUpper(m.VCodec), m.Width, m.Height, fmtDuration(m.Duration))
	if len(why) > 0 {
		before += " · " + strings.Join(why, ", ")
	}
	return &Action{Kind: actReencode, MediaID: m.ID, Before: before,
		After:  fmt.Sprintf("%s · H.264 %d×%d · %.1f Mbps", path.Join(path.Dir(m.Rel), newName), tw, th, mbps),
		Params: map[string]any{"target": target, "bitrate_k": bitK, "name": newName}, SizeBefore: m.Size, SizeAfter: est}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fmtDuration(s float64) string {
	d := int(s + 0.5)
	if d >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", d/3600, d/60%60, d%60)
	}
	return fmt.Sprintf("%d:%02d", d/60, d%60)
}

// imageSize reads only the header. Orientation is not applied (it doesn't change the size limit).
func imageSize(p string) (int, int) {
	f, err := os.Open(p)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	if cfg, _, err := image.DecodeConfig(f); err == nil {
		return cfg.Width, cfg.Height
	}
	// WebP/BMP: ask ffprobe
	out, err := exec.Command(ffprobeBin, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", p).Output()
	if err == nil {
		var w, h int
		fmt.Sscanf(strings.TrimSpace(string(out)), "%dx%d", &w, &h)
		return w, h
	}
	return 0, 0
}

// fileOrientation reads the EXIF orientation of a JPEG (1 when unknown).
func fileOrientation(p string) int {
	f, err := os.Open(p)
	if err != nil {
		return 1
	}
	defer f.Close()
	head := make([]byte, 128*1024)
	n, _ := io.ReadFull(f, head)
	if n > 2 && head[0] == 0xFF && head[1] == 0xD8 {
		return jpegOrientation(head[:n])
	}
	return 1
}

func fitInside(w, h, max int) (int, int) {
	if w <= max && h <= max || w <= 0 || h <= 0 {
		return w, h
	}
	if w >= h {
		return max, int(float64(h)*float64(max)/float64(w) + 0.5)
	}
	return int(float64(w)*float64(max)/float64(h) + 0.5), max
}

// videoTarget: the shorter side becomes at most `target`, both sides even.
func videoTarget(w, h, target int) (int, int) {
	if w <= 0 || h <= 0 {
		return w, h
	}
	short := w
	if h < short {
		short = h
	}
	if short <= target {
		return w &^ 1, h &^ 1
	}
	f := float64(target) / float64(short)
	tw := int(math.Round(float64(w)*f/2)) * 2
	th := int(math.Round(float64(h)*f/2)) * 2
	return tw, th
}

// ---------- applying (shared by images and videos) ----------

func (r *TaskRunner) applyContent(ctx context.Context, lib *Library, a *actRow, by string, taskID int64) (int64, error) {
	m, err := r.mediaByID(a.MediaID)
	if err != nil {
		return 0, err
	}
	root := lib.Root(m.PathID)
	src := filepath.Join(root, filepath.FromSlash(m.Rel))
	dir := filepath.Dir(src)
	tmp := filepath.Join(dir, ".phos-"+strconv.FormatInt(m.ID, 10)+".tmp")
	newName := paramStr(a.Params, "name")
	if !validFileName(newName) || mediaKind(newName) != m.Kind {
		return 0, fmt.Errorf("bad new name %q", newName)
	}

	// Interrupted while swapping files last time? Finish or roll back.
	if a.State == "committing" {
		n, err := r.resumeCommit(lib, a, m, tmp)
		if err == nil && a.Kind == actJoinVideos {
			err = r.trashOtherParts(lib, a, by)
		}
		return n, err
	}
	if stale(a, m) {
		return 0, errStale
	}
	os.Remove(tmp)
	defer os.Remove(tmp)
	r.setLive(taskID, func(l *liveStatus) { l.Current, l.Pct = m.Rel, 0 })

	switch a.Kind {
	case actOptimizeImg:
		if err := optimizeImage(ctx, src, tmp, int(paramInt(a.Params, "max_px")), int(paramInt(a.Params, "quality")),
			strings.EqualFold(path.Ext(newName), ".jpg"), paramInt(a.Params, "max_kb")*1024); err != nil {
			return 0, err
		}
		if m.Mtime > 0 { // keep the photo's file date
			t := time.Unix(m.Mtime, 0)
			os.Chtimes(tmp, t, t)
		}
	case actReencode:
		note, err := r.reencode(ctx, m, src, tmp, int(paramInt(a.Params, "target")), int(paramInt(a.Params, "bitrate_k")), taskID)
		if err != nil {
			return 0, err
		}
		a.Undo["note"] = note
		if m.Mtime > 0 {
			t := time.Unix(m.Mtime, 0)
			os.Chtimes(tmp, t, t)
		}
	case actJoinVideos:
		r.setLive(taskID, func(l *liveStatus) { l.Current = m.Rel + " (joining)" })
		if a.Params["review"] == true {
			// Leave the joined video aside for the user to check; nothing in the album changes yet.
			rp := reviewPath(lib, m, a.ID, newName)
			if err := os.MkdirAll(filepath.Dir(rp), 0o755); err != nil {
				return 0, err
			}
			if err := r.joinInto(ctx, lib, a, rp); err != nil {
				os.Remove(rp)
				return 0, err
			}
			a.Undo["review"] = rp
			st, _ := os.Stat(rp)
			var sz int64
			if st != nil {
				sz = st.Size()
			}
			return sz, errReview
		}
		if err := r.joinInto(ctx, lib, a, tmp); err != nil {
			return 0, err
		}
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	st, err := os.Stat(tmp)
	if err != nil || st.Size() == 0 {
		return 0, fmt.Errorf("no output was written")
	}
	n, err := r.commitReplace(lib, a, m, tmp, newName, by)
	if err == nil && a.Kind == actJoinVideos {
		err = r.trashOtherParts(lib, a, by)
	}
	return n, err
}

// commitReplace swaps the new file in: original → Bin, new file → final name, index updated.
func (r *TaskRunner) commitReplace(lib *Library, a *actRow, m *mediaRow, tmp, newName, by string) (int64, error) {
	root := lib.Root(m.PathID)
	dir := path.Dir(m.Rel)
	if dir == "." {
		dir = ""
	}
	finalRel := path.Join(dir, newName)
	if finalRel != m.Rel && exists(filepath.Join(root, filepath.FromSlash(finalRel))) {
		base, ext := strings.TrimSuffix(newName, path.Ext(newName)), path.Ext(newName)
		for i := 1; ; i++ {
			finalRel = path.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
			if !exists(filepath.Join(root, filepath.FromSlash(finalRel))) {
				break
			}
		}
	}
	for k, v := range map[string]any{"old_rel": m.Rel, "old_name": m.Name, "old_size": m.Size, "old_mtime": m.Mtime, "path_id": m.PathID,
		"old_vcodec": m.VCodec, "old_acodec": m.ACodec, "old_w": m.Width, "old_h": m.Height, "old_dur": m.Duration, "old_bitrate": m.Bitrate,
		"old_quality": m.Quality, "new_rel": finalRel, "tmp": tmp} {
		a.Undo[k] = v
	}
	r.saveUndo(a, "committing")
	tid, err := r.a.trashFile(lib, m.PathID, m.Rel, m.Name, m.Kind, m.Size, by)
	if err != nil {
		r.saveUndo(a, "pending")
		return 0, fmt.Errorf("could not move the original to the bin: %w", err)
	}
	a.Undo["trash_id"] = tid
	r.saveUndo(a, "committing")
	dst := filepath.Join(root, filepath.FromSlash(finalRel))
	if err := os.Rename(tmp, dst); err != nil {
		r.a.untrashFile(tid)
		r.saveUndo(a, "pending")
		return 0, err
	}
	return r.finishReplace(m, a, dst, finalRel)
}

// finishReplace updates the index row for the new file (same id: favourites and lists stay).
func (r *TaskRunner) finishReplace(m *mediaRow, a *actRow, dst, finalRel string) (int64, error) {
	st, err := os.Stat(dst)
	if err != nil {
		return 0, err
	}
	name := path.Base(finalRel)
	db := r.a.db
	if m.Kind == "video" {
		pr, err := probeVideo(context.Background(), r.a.cfg.FFprobe, dst)
		if err == nil {
			db.Exec(`UPDATE media SET width=$2, height=$3, duration=$4, vcodec=$5, acodec=$6, bitrate=$7, quality=$8, probed=TRUE WHERE id=$1`,
				m.ID, pr.Width, pr.Height, pr.Duration, pr.VCodec, pr.ACodec, pr.Bitrate, qualityClass(pr.Width, pr.Height))
		}
	}
	if _, err := db.Exec(`UPDATE media SET rel_path=$2, name=$3, sort_name=$4, size=$5, mtime=$6, thumb_state=0 WHERE id=$1`,
		m.ID, finalRel, name, strings.ToLower(name), st.Size(), st.ModTime().Unix()); err != nil {
		return 0, err
	}
	removeThumb(r.a.cfg.DataDir, m.ID) // rebuilt the next time it's shown
	return st.Size(), nil
}

// resumeCommit finishes a swap that a crash or restart interrupted.
func (r *TaskRunner) resumeCommit(lib *Library, a *actRow, m *mediaRow, tmp string) (int64, error) {
	root := lib.Root(m.PathID)
	newRel := paramStr(a.Undo, "new_rel")
	dst := filepath.Join(root, filepath.FromSlash(newRel))
	tid := paramInt(a.Undo, "trash_id")
	switch {
	case tid > 0 && exists(dst):
		return r.finishReplace(m, a, dst, newRel)
	case tid > 0 && exists(tmp):
		if err := os.Rename(tmp, dst); err != nil {
			return 0, err
		}
		return r.finishReplace(m, a, dst, newRel)
	case tid == 0 && exists(filepath.Join(root, filepath.FromSlash(m.Rel))):
		os.Remove(tmp)
		r.saveUndo(a, "pending")
		return 0, fmt.Errorf("interrupted; run the task again to redo this file")
	}
	return 0, fmt.Errorf("interrupted while swapping files; check %s and the Bin", m.Rel)
}

// undoReplace puts the original back and restores the index row.
func (r *TaskRunner) undoReplace(lib *Library, a *actRow) error {
	m, err := r.mediaByID(a.MediaID)
	if err != nil {
		return err
	}
	tid := paramInt(a.Undo, "trash_id")
	oldRel := paramStr(a.Undo, "old_rel")
	if tid == 0 || oldRel == "" {
		return fmt.Errorf("no undo information")
	}
	root := lib.Root(m.PathID)
	cur := filepath.Join(root, filepath.FromSlash(m.Rel))
	// Keep the optimised file aside until the original is back.
	aside := cur + ".phos-undo"
	if err := os.Rename(cur, aside); err != nil {
		return err
	}
	if _, _, err := r.a.untrashFile(tid); err != nil {
		os.Rename(aside, cur)
		return err
	}
	os.Remove(aside)
	name := paramStr(a.Undo, "old_name")
	_, err = r.a.db.Exec(`UPDATE media SET rel_path=$2, name=$3, sort_name=$4, size=$5, mtime=$6, vcodec=$7, acodec=$8, width=$9, height=$10,
		duration=$11, bitrate=$12, quality=$13, thumb_state=0 WHERE id=$1`, m.ID, oldRel, name, strings.ToLower(name),
		paramInt(a.Undo, "old_size"), paramInt(a.Undo, "old_mtime"), paramStr(a.Undo, "old_vcodec"), paramStr(a.Undo, "old_acodec"),
		paramInt(a.Undo, "old_w"), paramInt(a.Undo, "old_h"), paramFloat(a.Undo, "old_dur"), paramInt(a.Undo, "old_bitrate"), paramStr(a.Undo, "old_quality"))
	removeThumb(r.a.cfg.DataDir, m.ID)
	return err
}

func paramFloat(p map[string]any, k string) float64 {
	switch v := p[k].(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// ---------- photos ----------

func optimizeImage(ctx context.Context, src, dst string, maxPx, quality int, toJPEG bool, maxBytes int64) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var img image.Image
	isJPEG := len(raw) > 2 && raw[0] == 0xFF && raw[1] == 0xD8
	img, _, err = image.Decode(bytes.NewReader(raw))
	if err != nil {
		// WebP/BMP and friends: let ffmpeg decode to PNG
		out, ferr := exec.CommandContext(ctx, ffmpegBin, "-v", "error", "-i", src, "-frames:v", "1", "-f", "image2pipe", "-vcodec", "png", "pipe:1").Output()
		if ferr != nil {
			return fmt.Errorf("could not read the image: %v", err)
		}
		if img, err = png.Decode(bytes.NewReader(out)); err != nil {
			return fmt.Errorf("could not read the image: %v", err)
		}
	}
	orient := 1
	if isJPEG {
		orient = jpegOrientation(raw[:min(len(raw), 256*1024)])
	}
	b := img.Bounds()
	if b.Dx()*b.Dy() > 200_000_000 {
		return fmt.Errorf("image too large (%d×%d)", b.Dx(), b.Dy())
	}
	small := applyOrientation(downscale(img, maxPx), orient)
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if toJPEG || isJPEG {
		encode := func(im image.Image, q int) ([]byte, error) {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: q}); err != nil {
				return nil, err
			}
			out := buf.Bytes()
			if isJPEG {
				out = withExif(out, raw) // keep date, camera and GPS; orientation is now 1
			}
			return out, nil
		}
		out, err := fitJPEG(ctx, small, quality, maxBytes, encode)
		if err != nil {
			f.Close()
			return err
		}
		_, err = f.Write(out)
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, small)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// check: the result opens and has a sensible size
	cf, err := os.Open(dst)
	if err != nil {
		return err
	}
	defer cf.Close()
	cfg, _, err := image.DecodeConfig(cf)
	if err != nil || cfg.Width < 16 || cfg.Height < 16 {
		return fmt.Errorf("the new image did not check out")
	}
	return nil
}

// withExif copies the original APP1/EXIF segment into a new JPEG, with Orientation set to 1.
func withExif(newJPEG, orig []byte) []byte {
	for i := 2; i+4 < len(orig) && i < 256*1024; {
		if orig[i] != 0xFF {
			break
		}
		marker := orig[i+1]
		seg := int(orig[i+2])<<8 | int(orig[i+3])
		if marker == 0xDA || i+2+seg > len(orig) {
			break
		}
		if marker == 0xE1 && seg > 8 && string(orig[i+4:i+10]) == "Exif\x00\x00" {
			app1 := append([]byte{}, orig[i:i+2+seg]...)
			resetOrientation(app1[10:])
			out := make([]byte, 0, len(newJPEG)+len(app1))
			out = append(out, newJPEG[:2]...) // SOI
			out = append(out, app1...)
			return append(out, newJPEG[2:]...)
		}
		i += 2 + seg
	}
	return newJPEG
}

func resetOrientation(t []byte) {
	if len(t) < 8 {
		return
	}
	le := t[0] == 'I'
	u16 := func(o int) int {
		if le {
			return int(t[o]) | int(t[o+1])<<8
		}
		return int(t[o])<<8 | int(t[o+1])
	}
	off := 0
	if le {
		off = int(t[4]) | int(t[5])<<8 | int(t[6])<<16 | int(t[7])<<24
	} else {
		off = int(t[4])<<24 | int(t[5])<<16 | int(t[6])<<8 | int(t[7])
	}
	if off <= 0 || off+2 > len(t) {
		return
	}
	n := u16(off)
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return
		}
		if u16(e) == 0x0112 {
			if le {
				t[e+8], t[e+9] = 1, 0
			} else {
				t[e+8], t[e+9] = 0, 1
			}
			return
		}
	}
}

// ---------- videos ----------

type videoInfo struct {
	W, H     int // as displayed (rotation applied)
	Rotation int
	Duration float64
	VCodec   string
	ACodec   string
	PixFmt   string
	Transfer string
}

func (v videoInfo) hdr() bool {
	return v.Transfer == "smpte2084" || v.Transfer == "arib-std-b67"
}

func probeDetail(ctx context.Context, ffprobe, p string) (*videoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json", "-show_streams", "-show_format", p).Output()
	if err != nil {
		return nil, err
	}
	var d struct {
		Streams []struct {
			CodecType string            `json:"codec_type"`
			CodecName string            `json:"codec_name"`
			Width     int               `json:"width"`
			Height    int               `json:"height"`
			PixFmt    string            `json:"pix_fmt"`
			Transfer  string            `json:"color_transfer"`
			Tags      map[string]string `json:"tags"`
			SideData  []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		return nil, err
	}
	v := &videoInfo{}
	v.Duration, _ = strconv.ParseFloat(d.Format.Duration, 64)
	for _, s := range d.Streams {
		if s.CodecType == "video" && v.VCodec == "" && s.CodecName != "mjpeg" && s.CodecName != "png" {
			v.VCodec, v.W, v.H, v.PixFmt, v.Transfer = s.CodecName, s.Width, s.Height, s.PixFmt, s.Transfer
			rot := 0.0
			if r, ok := s.Tags["rotate"]; ok {
				rot, _ = strconv.ParseFloat(r, 64)
			}
			for _, sd := range s.SideData {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			v.Rotation = ((int(rot) % 360) + 360) % 360
			if v.Rotation == 90 || v.Rotation == 270 {
				v.W, v.H = v.H, v.W
			}
		}
		if s.CodecType == "audio" && v.ACodec == "" {
			v.ACodec = s.CodecName
		}
	}
	if v.VCodec == "" {
		return nil, fmt.Errorf("no video stream")
	}
	return v, nil
}

// encodeModes: the order to try, best first (like the normalizer's fallback chain).
func (r *TaskRunner) encodeModes(src *videoInfo) []string {
	hw := r.a.cfg.HWAccel
	if src.hdr() {
		switch hw {
		case "qsv":
			return []string{"hdr-qsv", "hdr-cpu", "safe"}
		case "vaapi":
			return []string{"hdr-vaapi", "hdr-cpu", "safe"}
		}
		return []string{"hdr-cpu", "safe"}
	}
	switch hw {
	case "qsv":
		if src.Rotation == 0 {
			return []string{"qsv-full", "qsv", "cpu", "safe"}
		}
		return []string{"qsv", "cpu", "safe"}
	case "vaapi":
		return []string{"vaapi", "cpu", "safe"}
	case "v4l2m2m":
		return []string{"v4l2", "cpu", "safe"}
	}
	return []string{"cpu", "safe"}
}

const tonemapCPU = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"

func (r *TaskRunner) encodeArgs(mode string, src *videoInfo, in, out string, tw, th, bitK int) []string {
	dev := r.a.cfg.RenderDevice
	vb := strconv.Itoa(bitK) + "k"
	maxr := strconv.Itoa(bitK*3/2) + "k"
	buf := strconv.Itoa(bitK*2) + "k"
	scale := fmt.Sprintf("scale=%d:%d", tw, th)
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-progress", "pipe:1", "-nostats"}
	var vf string
	var venc []string
	switch mode {
	case "qsv-full": // decode, scale and encode on the GPU
		args = append(args, "-init_hw_device", "vaapi=va:"+dev, "-init_hw_device", "qsv=qs@va", "-filter_hw_device", "qs",
			"-hwaccel", "qsv", "-hwaccel_output_format", "qsv")
		vf = fmt.Sprintf("vpp_qsv=w=%d:h=%d:format=nv12", tw, th)
		venc = []string{"-c:v", "h264_qsv", "-preset", "medium"}
	case "qsv": // decode on the CPU, encode on the GPU
		args = append(args, "-init_hw_device", "vaapi=va:"+dev, "-init_hw_device", "qsv=qs@va", "-filter_hw_device", "qs")
		vf = scale + ",format=nv12,hwupload=extra_hw_frames=64"
		venc = []string{"-c:v", "h264_qsv", "-preset", "medium"}
	case "hdr-qsv":
		args = append(args, "-init_hw_device", "vaapi=va:"+dev, "-init_hw_device", "qsv=qs@va", "-filter_hw_device", "qs")
		vf = tonemapCPU + "," + scale + ",format=nv12,hwupload=extra_hw_frames=64"
		venc = []string{"-c:v", "h264_qsv", "-preset", "medium"}
	case "vaapi":
		args = append(args, "-vaapi_device", dev)
		vf = scale + ",format=nv12,hwupload"
		venc = []string{"-c:v", "h264_vaapi"}
	case "hdr-vaapi":
		args = append(args, "-vaapi_device", dev)
		vf = tonemapCPU + "," + scale + ",format=nv12,hwupload"
		venc = []string{"-c:v", "h264_vaapi"}
	case "v4l2":
		vf = scale + ",format=yuv420p"
		venc = []string{"-c:v", "h264_v4l2m2m"}
	case "hdr-cpu":
		vf = tonemapCPU + "," + scale + ",format=yuv420p"
		venc = []string{"-c:v", "libx264", "-preset", "medium", "-profile:v", "high"}
	case "cpu":
		vf = scale + ",format=yuv420p"
		venc = []string{"-c:v", "libx264", "-preset", "medium", "-profile:v", "high"}
	default: // safe: no tricks, constant quality
		vf = scale + ":flags=bicubic,format=yuv420p"
		venc = []string{"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "main", "-crf", "21"}
	}
	args = append(args, "-i", in, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn", "-map_metadata", "0", "-vf", vf)
	args = append(args, venc...)
	if mode != "safe" {
		args = append(args, "-b:v", vb, "-maxrate", maxr, "-bufsize", buf)
	}
	if strings.HasPrefix(mode, "hdr") {
		args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709")
	}
	if src.ACodec == "aac" && mode != "safe" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ac", "2")
	}
	return append(args, "-movflags", "+faststart", "-f", "mp4", out)
}

// reencode tries each mode until one produces a file that checks out. Returns which mode worked.
func (r *TaskRunner) reencode(ctx context.Context, m *mediaRow, src, tmp string, target, bitK int, taskID int64) (string, error) {
	info, err := probeDetail(ctx, r.a.cfg.FFprobe, src)
	if err != nil {
		return "", fmt.Errorf("could not read the video: %v", err)
	}
	tw, th := videoTarget(info.W, info.H, target)
	var errs []string
	for _, mode := range r.encodeModes(info) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		os.Remove(tmp)
		args := r.encodeArgs(mode, info, src, tmp, tw, th, bitK)
		if err := r.runEncode(ctx, args, info.Duration, taskID); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			errs = append(errs, mode+": "+err.Error())
			continue
		}
		if err := r.verifyVideo(ctx, tmp, info, tw, th); err != nil {
			errs = append(errs, mode+": "+err.Error())
			continue
		}
		return mode, nil
	}
	return "", fmt.Errorf("every encode mode failed (%s)", strings.Join(errs, "; "))
}

// runEncode runs ffmpeg at low priority and reports progress from -progress.
func (r *TaskRunner) runEncode(ctx context.Context, args []string, dur float64, taskID int64) error {
	name, all := r.a.cfg.FFmpeg, args
	if nice, err := exec.LookPath("nice"); err == nil {
		name, all = nice, append([]string{"-n", "10", r.a.cfg.FFmpeg}, args...)
	}
	cmd := exec.CommandContext(ctx, name, all...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "out_time_us="); ok && dur > 0 {
			if us, err := strconv.ParseFloat(v, 64); err == nil {
				pct := math.Min(99.9, us/1e6/dur*100)
				r.setLive(taskID, func(l *liveStatus) { l.Pct = pct })
			}
		}
	}
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

// verifyVideo: H.264, full length, upright, the expected size, and it decodes in the middle.
func (r *TaskRunner) verifyVideo(ctx context.Context, p string, src *videoInfo, tw, th int) error {
	v, err := probeDetail(ctx, r.a.cfg.FFprobe, p)
	if err != nil {
		return fmt.Errorf("result unreadable")
	}
	if v.VCodec != "h264" {
		return fmt.Errorf("result is %s, not H.264", v.VCodec)
	}
	if diff := math.Abs(v.Duration - src.Duration); src.Duration > 0 && diff > math.Max(1.5, src.Duration*0.02) {
		return fmt.Errorf("result is %.1f s long instead of %.1f s", v.Duration, src.Duration)
	}
	if v.Rotation != 0 || (v.W > v.H) != (src.W > src.H) && v.W != v.H {
		return fmt.Errorf("result is not upright")
	}
	if abs(v.W-tw) > 2 || abs(v.H-th) > 2 {
		return fmt.Errorf("result is %d×%d instead of %d×%d", v.W, v.H, tw, th)
	}
	mid := strconv.FormatFloat(v.Duration/2, 'f', 2, 64)
	if err := exec.CommandContext(ctx, r.a.cfg.FFmpeg, "-v", "error", "-ss", mid, "-i", p, "-frames:v", "3", "-f", "null", "-").Run(); err != nil {
		return fmt.Errorf("result does not decode")
	}
	return nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// fitJPEG encodes at the chosen quality and, with a size limit, finds the highest quality
// (down to 70) that fits; when even that is too big, it takes away pixels (15% per step,
// not below 800 px on the long side) and searches again. The smallest try is kept if
// nothing fits.
func fitJPEG(ctx context.Context, img image.Image, quality int, maxBytes int64, encode func(image.Image, int) ([]byte, error)) ([]byte, error) {
	out, err := encode(img, quality)
	if err != nil || maxBytes <= 0 || int64(len(out)) <= maxBytes {
		return out, err
	}
	const floor = 70
	best := out
	cur := img
	for step := 0; step < 12; step++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lo, hi := floor, quality
		if lo > hi {
			lo = hi
		}
		var fit []byte
		for lo <= hi { // highest quality that fits
			q := (lo + hi) / 2
			b, err := encode(cur, q)
			if err != nil {
				return nil, err
			}
			if int64(len(b)) < int64(len(best)) {
				best = b
			}
			if int64(len(b)) <= maxBytes {
				fit, lo = b, q+1
			} else {
				hi = q - 1
			}
		}
		if fit != nil {
			return fit, nil
		}
		bd := cur.Bounds()
		long := bd.Dx()
		if bd.Dy() > long {
			long = bd.Dy()
		}
		next := int(float64(long) * 0.85)
		if next < 800 {
			break
		}
		cur = downscale(cur, next)
	}
	return best, nil
}
