// plug_join.go: the "Video joiner". Old phones split one recording into several short
// files (a 60 s clip as six 10 s parts). This tool finds such parts and joins them back.
//
//   - Album or library: in each album, videos that follow each other are chained when
//     they have the same format (codec, size, frame rate, audio) and the next one starts
//     where the previous ended (file times), or their names count up (VID_0001, VID_0002).
//     Optionally the last frame of a part must look like the first frame of the next.
//   - Selected videos: joined in the order they were recorded, if their formats match.
//
// Parts are joined without re-encoding (ffmpeg concat, streams copied), so it is fast and
// lossless. Videos you select yourself that are not the same kind (another codec, size or
// frame rate) are re-encoded into one H.264/AAC MP4 instead, if "reencode" is on (default). The result must be as long as the parts together. It takes the first part's
// place (same Phos item); all parts go to the Bin, so Undo restores them.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const actJoinVideos = "join_videos" // params: parts [ids, first = MediaID], name

type videoJoiner struct{}

func (videoJoiner) Info() PluginInfo {
	return PluginInfo{
		ID: "video-join", Name: "Video joiner", Version: "1.0", Source: "builtin",
		Description: "Finds videos that old phones split into short parts and joins them back into one, without re-encoding. The parts go to the Bin.",
		Params: []PluginParam{
			{Key: "times", Label: "Use the files' times", Type: "bool", Default: true,
				Help: "Parts follow each other in time. Turn off when the times are not reliable (files copied or changed later); then the names and the pictures decide."},
			{Key: "max_gap", Label: "Largest pause between parts (seconds)", Type: "int", Default: 5,
				Help: "How far apart the end of one part and the start of the next may be, by the files' times."},
			{Key: "names", Label: "Also when the names count up", Type: "bool", Default: true,
				Help: "VID_0001, VID_0002… in a row, for files whose times were lost when copying."},
			{Key: "frames", Label: "Check that the pictures continue", Type: "bool", Default: true,
				Help: "The last frame of a part must look like the first frame of the next."},
			{Key: "convert", Label: "Then make it play in every browser", Type: "bool", Default: true,
				Help: "Joined videos that browsers can't play (for example .3gp from old phones) are converted to H.264 MP4 afterwards, in a Video optimiser task you can follow and undo."},
			{Key: "reencode", Label: "Join different kinds of video by re-encoding", Type: "bool", Default: true,
				Help: "For videos you select yourself: when they differ (codec, picture size, frame rate…), they become one H.264 MP4. Slower, with a very small loss of quality; smaller pictures get black bars. Videos the tool finds by itself are only joined when they are the same kind."},
			{Key: "review", Label: "Let me check each joined video first", Type: "bool", Default: true,
				Help: "The task stops when the joined videos are ready. Play each one, then approve it (it replaces the parts) or reject it (the parts stay)."},
		},
	}
}

// joinInfo is what decides whether two files can be glued together without re-encoding.
type joinInfo struct {
	format string // codec, size, frame rate, pixel format, rotation, audio
	dur    float64
	w, h   int     // as shown (rotation applied)
	fps    float64 //
	audio  bool    //
}

func probeJoin(ctx context.Context, ffprobe, p string) (*joinInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json", "-show_streams", "-show_format", p).Output()
	if err != nil {
		return nil, err
	}
	var pr struct {
		Streams []struct {
			Type       string `json:"codec_type"`
			Codec      string `json:"codec_name"`
			Profile    string `json:"profile"`
			W          int    `json:"width"`
			H          int    `json:"height"`
			Rate       string `json:"r_frame_rate"`
			PixFmt     string `json:"pix_fmt"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
			Tags       struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &pr); err != nil {
		return nil, err
	}
	var v, a []string
	ji := &joinInfo{}
	for _, s := range pr.Streams {
		switch s.Type {
		case "video":
			rot := s.Tags.Rotate
			for _, sd := range s.SideData {
				if sd.Rotation != 0 {
					rot = strconv.Itoa(int(sd.Rotation))
				}
			}
			v = append(v, fmt.Sprintf("%s/%s/%dx%d/%s/%s/r%s", s.Codec, s.Profile, s.W, s.H, s.Rate, s.PixFmt, rot))
			ji.w, ji.h = s.W, s.H
			if r, _ := strconv.Atoi(rot); r%180 != 0 {
				ji.w, ji.h = s.H, s.W
			}
			if n, d, ok := strings.Cut(s.Rate, "/"); ok {
				nf, _ := strconv.ParseFloat(n, 64)
				df, _ := strconv.ParseFloat(d, 64)
				if df > 0 {
					ji.fps = nf / df
				}
			}
		case "audio":
			a = append(a, fmt.Sprintf("%s/%s/%d", s.Codec, s.SampleRate, s.Channels))
			ji.audio = true
		}
	}
	if len(v) != 1 {
		return nil, fmt.Errorf("not a single-video file")
	}
	ji.dur, _ = strconv.ParseFloat(pr.Format.Duration, 64)
	ji.format = strings.Join(append(v, a...), "|")
	return ji, nil
}

// frameSig is a tiny grey picture (32×18) of the first or last frame.
func frameSig(ctx context.Context, ffmpeg, p string, last bool, dur float64) []byte {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := []string{"-v", "error"}
	if last {
		at := dur - 0.25
		if at < 0 {
			at = 0
		}
		args = append(args, "-ss", strconv.FormatFloat(at, 'f', 2, 64))
	}
	args = append(args, "-i", p, "-frames:v", "1", "-vf", "scale=32:18,format=gray", "-f", "rawvideo", "-")
	out, err := exec.CommandContext(ctx, ffmpeg, args...).Output()
	if err != nil || len(out) != 32*18 {
		return nil
	}
	return out
}

// frameDiff is the average difference of two signatures, 0 (same) to 255.
func frameDiff(a, b []byte) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return math.Inf(1)
	}
	var sum float64
	for i := range a {
		sum += math.Abs(float64(a[i]) - float64(b[i]))
	}
	return sum / float64(len(a))
}

// framesContinue: a split during recording leaves nearly the same picture on both sides.
const framesContinue = 22.0

var trailingNum = regexp.MustCompile(`^(.*?)(\d+)$`)

// countsUp tells whether b's name is a's name with the number one higher (VID_0009 → VID_0010).
func countsUp(a, b string) bool {
	ma := trailingNum.FindStringSubmatch(strings.TrimSuffix(a, path.Ext(a)))
	mb := trailingNum.FindStringSubmatch(strings.TrimSuffix(b, path.Ext(b)))
	if ma == nil || mb == nil || !strings.EqualFold(ma[1], mb[1]) || !strings.EqualFold(path.Ext(a), path.Ext(b)) {
		return false
	}
	na, _ := strconv.Atoi(ma[2])
	nb, _ := strconv.Atoi(mb[2])
	return nb == na+1
}

type joinPart struct {
	m    scopeMedia
	info *joinInfo
}

func (videoJoiner) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	manual := paramIDs(p.Params, "videos")
	var media []scopeMedia
	if len(manual) > 0 {
		all, err := p.Media(ctx)
		if err != nil {
			return nil, err
		}
		want := map[int64]bool{}
		for _, id := range manual {
			want[id] = true
		}
		for _, m := range all {
			if want[m.ID] {
				media = append(media, m)
			}
		}
		if len(media) < 2 {
			return nil, fmt.Errorf("choose at least two videos")
		}
	} else {
		all, err := p.Media(ctx)
		if err != nil {
			return nil, err
		}
		media = all
	}
	ffprobe, ffmpeg := p.App.cfg.FFprobe, p.App.cfg.FFmpeg
	maxGap := float64(clampInt(p.Int("max_gap", 5), 0, 600))
	useNames, useFrames := p.Bool("names"), p.Bool("frames")
	_, hasTimes := p.Params["times"]
	useTimes := p.Bool("times") || !hasTimes
	review := p.Bool("review")

	// videos per album, in recording order (end time = file time; start = end − length)
	byFolder := map[int64][]scopeMedia{}
	var folders []int64
	for _, m := range media {
		if m.Kind != "video" || m.Duration <= 0 {
			continue
		}
		if _, ok := byFolder[m.FolderID]; !ok {
			folders = append(folders, m.FolderID)
		}
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}
	start := func(m scopeMedia) float64 { return float64(m.Mtime) - m.Duration }
	before := func(a, b scopeMedia) bool { // recording order: by time, or by name when times can't be trusted
		if useTimes {
			if sa, sb := start(a), start(b); sa != sb {
				return sa < sb
			}
		}
		return a.Name < b.Name
	}
	var chains [][]joinPart
	reencodeWhy := "" // set when the chosen videos differ: they are re-encoded into one MP4
	if len(manual) > 0 {
		// The chosen videos, wherever they are, in recording order (then by name).
		var list []scopeMedia
		for _, f := range folders {
			list = append(list, byFolder[f]...)
		}
		sort.SliceStable(list, func(i, j int) bool { return before(list[i], list[j]) })
		_, hasRe := p.Params["reencode"]
		allowRe := p.Bool("reencode") || !hasRe
		var chain []joinPart
		for _, m := range list {
			ji, err := probeJoin(ctx, ffprobe, m.Abs)
			if err != nil {
				return nil, fmt.Errorf("%s can't be read: %v", m.Rel, err)
			}
			if len(chain) > 0 && ji.format != chain[0].info.format {
				if !allowRe {
					return nil, fmt.Errorf("%s and %s are not the same kind of video (%s), so they can't be joined without re-encoding",
						chain[0].m.Name, m.Name, formatDiff(chain[0].info.format, ji.format))
				}
				if reencodeWhy == "" {
					reencodeWhy = formatDiff(chain[0].info.format, ji.format)
				}
			}
			chain = append(chain, joinPart{m, ji})
		}
		if len(chain) < 2 {
			return nil, fmt.Errorf("choose at least two videos")
		}
		chains = append(chains, chain)
	} else {
		done := 0
		for _, f := range folders {
			list := byFolder[f]
			if len(list) < 2 {
				done += len(list)
				continue
			}
			sort.SliceStable(list, func(i, j int) bool { return before(list[i], list[j]) })
			var chain []joinPart
			var prevInfo *joinInfo
			flush := func() {
				if len(chain) >= 2 {
					chains = append(chains, chain)
				}
				chain = nil
			}
			for i, m := range list {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				done++
				if done%20 == 0 {
					p.Progress(done, len(media))
				}
				ji, err := probeJoin(ctx, ffprobe, m.Abs)
				if err != nil {
					flush()
					prevInfo = nil
					continue
				}
				link := false
				if i > 0 && prevInfo != nil && ji.format == prevInfo.format {
					prev := list[i-1]
					gap := start(m) - float64(prev.Mtime)
					timeOK := useTimes && gap >= -3 && gap <= maxGap
					nameOK := useNames && countsUp(prev.Name, m.Name)
					// Without times or names, neighbours in name order are candidates and the pictures decide.
					link = timeOK || nameOK || (!useTimes && !useNames && useFrames)
					if link && useFrames {
						d := frameDiff(frameSig(ctx, ffmpeg, prev.Abs, true, prev.Duration), frameSig(ctx, ffmpeg, m.Abs, false, 0))
						link = d <= framesContinue
					}
				}
				if !link {
					flush()
				}
				chain = append(chain, joinPart{m, ji})
				prevInfo = ji
			}
			flush()
		}
	}

	var acts []*Action
	for _, ch := range chains {
		first := ch[0].m
		ids := make([]any, 0, len(ch))
		names := make([]string, 0, len(ch))
		var total float64
		var size int64
		parts := make([]any, 0, len(ch))
		for _, jp := range ch {
			ids = append(ids, jp.m.ID)
			names = append(names, jp.m.Name)
			total += jp.info.dur
			size += jp.m.Size
			parts = append(parts, map[string]any{"id": jp.m.ID, "rel": jp.m.Rel, "size": jp.m.Size, "dur": jp.info.dur})
		}
		before := fmt.Sprintf("%s · %d parts · %s", path.Dir(first.Rel)+"/"+strings.Join(names, " + "), len(ch), fmtDuration(total))
		if path.Dir(first.Rel) == "." {
			before = fmt.Sprintf("%s · %d parts · %s", strings.Join(names, " + "), len(ch), fmtDuration(total))
		}
		params := map[string]any{"parts": parts, "ids": ids, "name": first.Name, "total": total, "review": review, "convert": p.Bool("convert")}
		after := fmt.Sprintf("%s · %s · one video", first.Rel, fmtDuration(total))
		if reencodeWhy != "" {
			// Not the same kind: one H.264 MP4, named after the first part.
			name := strings.TrimSuffix(first.Name, path.Ext(first.Name)) + ".mp4"
			if !strings.EqualFold(name, first.Name) && exists(filepath.Join(filepath.Dir(first.Abs), name)) {
				name = strings.TrimSuffix(first.Name, path.Ext(first.Name)) + "-joined.mp4"
			}
			params["name"], params["reencode"], params["convert"] = name, true, false
			params["differs"] = reencodeWhy
			after = fmt.Sprintf("%s · %s · one video, re-encoded because they differ: %s", path.Join(path.Dir(first.Rel), name), fmtDuration(total), reencodeWhy)
		}
		acts = append(acts, &Action{Kind: actJoinVideos, MediaID: first.ID, Before: before, After: after,
			Params: params, SizeBefore: size, SizeAfter: size})
	}
	p.Progress(len(media), len(media))
	return acts, nil
}

// ---------- applying ----------

type partStamp struct {
	id   int64
	rel  string
	size int64
	dur  float64
}

func joinParts(a *actRow) []partStamp {
	var out []partStamp
	if list, ok := a.Params["parts"].([]any); ok {
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				out = append(out, partStamp{id: paramInt(m, "id"), rel: paramStr(m, "rel"), size: paramInt(m, "size"), dur: paramFloat(m, "dur")})
			}
		}
	}
	return out
}

// joinInto concatenates the parts (streams copied) into tmp and checks the result.
func (r *TaskRunner) joinInto(ctx context.Context, lib *Library, a *actRow, tmp string) error {
	parts := joinParts(a)
	if len(parts) < 2 {
		return fmt.Errorf("nothing to join")
	}
	var list bytes.Buffer
	var want float64
	var lastMtime int64
	var abss []string
	for _, ps := range parts {
		m, err := r.mediaByID(ps.id)
		if err != nil {
			return err
		}
		if m.Rel != ps.rel || m.Size != ps.size {
			return errStale
		}
		abs := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
		fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(abs, "'", `'\''`))
		abss = append(abss, abs)
		want += ps.dur
		lastMtime = m.Mtime
	}
	listFile := tmp + ".list"
	if err := os.WriteFile(listFile, list.Bytes(), 0o644); err != nil {
		return err
	}
	defer os.Remove(listFile)
	// keep the first part's container
	format, ok := map[string]string{"mp4": "mp4", "m4v": "mp4", "mov": "mov", "3gp": "3gp", "3g2": "3g2", "mkv": "matroska",
		"avi": "avi", "mpg": "mpeg", "mpeg": "mpeg", "ts": "mpegts", "mts": "mpegts", "m2ts": "mpegts"}[strings.TrimPrefix(strings.ToLower(path.Ext(paramStr(a.Params, "name"))), ".")]
	if !ok {
		format = "mp4"
	}
	args := []string{"-hide_banner", "-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", listFile,
		"-map", "0", "-c", "copy", "-map_metadata", "0"}
	if a.Params["reencode"] == true {
		var err error
		if args, err = reencodeJoinArgs(ctx, r.a.cfg.FFprobe, abss); err != nil {
			return err
		}
		format = "mp4"
	}
	if format == "mp4" || format == "mov" || format == "3gp" {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, "-f", format, tmp)
	cmd := exec.CommandContext(ctx, r.a.cfg.FFmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("join failed: %s", firstLine(stderr.String()))
	}
	got, err := probeJoin(ctx, r.a.cfg.FFprobe, tmp)
	if err != nil {
		return fmt.Errorf("the joined video can't be read: %v", err)
	}
	if tol := math.Max(1.5, want*0.02); math.Abs(got.dur-want) > tol {
		return fmt.Errorf("the joined video is %.1f s long, the parts %.1f s together", got.dur, want)
	}
	// The joined video keeps the recording's date: the time of its last part.
	if lastMtime > 0 {
		t := time.Unix(lastMtime, 0)
		os.Chtimes(tmp, t, t)
	}
	return nil
}

// reencodeJoinArgs: ffmpeg arguments that join videos of different kinds into one H.264/AAC
// stream. All parts get the largest picture (up to 1080 on the shorter side; smaller or
// differently shaped parts get black bars), the highest frame rate (up to 60) and stereo
// 48 kHz sound (silence for parts without sound).
func reencodeJoinArgs(ctx context.Context, ffprobe string, abss []string) ([]string, error) {
	infos := make([]*joinInfo, len(abss))
	W, H, fps := 0, 0, 0.0
	anyAudio := false
	for i, p := range abss {
		ji, err := probeJoin(ctx, ffprobe, p)
		if err != nil {
			return nil, fmt.Errorf("%s can't be read: %v", filepath.Base(p), err)
		}
		infos[i] = ji
		if ji.w*ji.h > W*H {
			W, H = ji.w, ji.h
		}
		fps = math.Max(fps, ji.fps)
		anyAudio = anyAudio || ji.audio
	}
	if W <= 0 || H <= 0 {
		return nil, fmt.Errorf("the picture size can't be read")
	}
	if short := min(W, H); short > 1080 {
		W, H = W*1080/short, H*1080/short
	}
	W, H = W/2*2, H/2*2
	if fps <= 0 || fps > 60 {
		fps = math.Min(math.Max(fps, 0), 60)
		if fps == 0 {
			fps = 30
		}
	}
	args := []string{"-hide_banner", "-v", "error", "-y"}
	for _, p := range abss {
		args = append(args, "-i", p)
	}
	var g strings.Builder
	var cat strings.Builder
	for i, ji := range infos {
		fmt.Fprintf(&g, "[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%.3f,format=yuv420p[v%d];",
			i, W, H, W, H, fps, i)
		fmt.Fprintf(&cat, "[v%d]", i)
		if anyAudio {
			if ji.audio {
				fmt.Fprintf(&g, "[%d:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo[a%d];", i, i)
			} else {
				fmt.Fprintf(&g, "anullsrc=r=48000:cl=stereo,atrim=duration=%.3f[a%d];", ji.dur, i)
			}
			fmt.Fprintf(&cat, "[a%d]", i)
		}
	}
	a := 0
	if anyAudio {
		a = 1
	}
	fmt.Fprintf(&g, "%sconcat=n=%d:v=1:a=%d[v]", cat.String(), len(abss), a)
	if anyAudio {
		g.WriteString("[a]")
	}
	args = append(args, "-filter_complex", g.String(), "-map", "[v]")
	if anyAudio {
		args = append(args, "-map", "[a]", "-c:a", "aac", "-b:a", "160k")
	}
	args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-map_metadata", "0")
	return args, nil
}

// trashOtherParts moves the parts after the first to the Bin (again after a restart: done ones are skipped).
func (r *TaskRunner) trashOtherParts(lib *Library, a *actRow, by string) error {
	var tids []any
	if prev, ok := a.Undo["part_trash"].([]any); ok {
		tids = prev
	}
	for _, ps := range joinParts(a)[1:] {
		m, err := r.mediaByID(ps.id)
		if err != nil {
			continue // already in the Bin
		}
		tid, err := r.a.trashMedia(m, lib, by)
		if err != nil {
			return fmt.Errorf("joined, but %s could not go to the Bin: %v", m.Name, err)
		}
		tids = append(tids, tid)
		a.Undo["part_trash"] = tids
		r.saveUndo(a, "committing")
	}
	return nil
}

func (r *TaskRunner) undoJoin(lib *Library, a *actRow, refresh map[string]bool) error {
	if list, ok := a.Undo["part_trash"].([]any); ok {
		for _, x := range list {
			root, rel, err := r.a.untrashFile(paramInt(map[string]any{"v": x}, "v"))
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
		}
		delete(a.Undo, "part_trash")
	}
	return r.undoReplace(lib, a)
}

// formatDiff says in words what differs between two join formats.
func formatDiff(a, b string) string {
	pa, pb := strings.Split(a, "|"), strings.Split(b, "|")
	var why []string
	va, vb := strings.Split(pa[0], "/"), strings.Split(pb[0], "/")
	names := []string{"video codec", "video profile", "picture size", "frame rate", "frame rate", "colour format", "rotation"}
	seen := map[string]bool{}
	for i := 0; i < len(va) && i < len(vb) && i < len(names); i++ {
		if va[i] != vb[i] && !seen[names[i]] {
			seen[names[i]] = true
			why = append(why, names[i])
		}
	}
	switch {
	case len(pa) != len(pb) && (len(pa) == 1 || len(pb) == 1):
		why = append(why, "one has no sound")
	case len(pa) != len(pb):
		why = append(why, "number of sound tracks")
	case strings.Join(pa[1:], "|") != strings.Join(pb[1:], "|"):
		why = append(why, "sound format")
	}
	if len(why) == 0 {
		return "different streams"
	}
	return strings.Join(why, ", ")
}

// ---------- review: check a joined video before it replaces the parts ----------

var errReview = fmt.Errorf("waiting for review")

// reviewPath is where a joined video waits for approval: a hidden folder in the library folder
// (same disk, so approving is a rename).
func reviewPath(lib *Library, m *mediaRow, actionID int64, name string) string {
	return filepath.Join(lib.Root(m.PathID), ".phos-review", fmt.Sprintf("%d%s", actionID, strings.ToLower(path.Ext(name))))
}

func (r *TaskRunner) actionByID(taskID, aid int64) (*actRow, error) {
	acts, err := r.actions(taskID, "review", "committing", "pending", "done", "rejected", "failed", "skipped", "excluded")
	if err != nil {
		return nil, err
	}
	for _, a := range acts {
		if a.ID == aid {
			return a, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

// approveJoin swaps an approved joined video in (first part → Bin, video → its place, other parts → Bin).
func (r *TaskRunner) approveJoin(t *taskRow, a *actRow) error {
	lib := r.a.libByID(t.LibID)
	if lib == nil {
		return fmt.Errorf("library not found")
	}
	r.mu.Lock()
	if r.busy[lib.ID] {
		r.mu.Unlock()
		return fmt.Errorf("another task is changing files in this library; try again when it finishes")
	}
	r.busy[lib.ID] = true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.busy, lib.ID); r.mu.Unlock() }()
	m, err := r.mediaByID(a.MediaID)
	if err != nil {
		return err
	}
	by := "tool: " + t.Plugin
	var size int64
	if a.State == "committing" {
		size, err = r.resumeCommit(lib, a, m, paramStr(a.Undo, "tmp"))
	} else {
		src := paramStr(a.Undo, "review")
		if src == "" || !exists(src) {
			return fmt.Errorf("the joined video is gone; run the task again")
		}
		for _, ps := range joinParts(a) { // nothing may have changed meanwhile
			pm, err := r.mediaByID(ps.id)
			if err != nil || pm.Rel != ps.rel || pm.Size != ps.size {
				return errStale
			}
		}
		size, err = r.commitReplace(lib, a, m, src, paramStr(a.Params, "name"), by)
	}
	if err == nil {
		err = r.trashOtherParts(lib, a, by)
	}
	if err != nil {
		return err
	}
	if p := paramStr(a.Undo, "review"); p != "" {
		os.Remove(filepath.Dir(p)) // the review folder, when it is now empty
	}
	delete(a.Undo, "review")
	u, _ := json.Marshal(a.Undo)
	r.a.db.Exec(`UPDATE task_actions SET state='done', error='', undo=$2, size_after=$3, done_at=now() WHERE id=$1`, a.ID, u, size)
	r.a.scanner.finalizeFolders(context.Background(), lib)
	r.afterReview(t.ID)
	return nil
}

// rejectJoin throws the joined video away; the parts stay as they are.
func (r *TaskRunner) rejectJoin(taskID int64, a *actRow) {
	if p := paramStr(a.Undo, "review"); p != "" {
		os.Remove(p)
		os.Remove(filepath.Dir(p)) // only when empty
	}
	r.a.db.Exec(`UPDATE task_actions SET state='rejected', error='', done_at=now() WHERE id=$1`, a.ID)
	r.afterReview(taskID)
}

// afterReview closes the task once nothing waits for a decision any more.
func (r *TaskRunner) afterReview(taskID int64) {
	r.refreshTotals(taskID)
	var left int
	r.a.db.QueryRow(`SELECT count(*) FROM task_actions WHERE task_id=$1 AND state='review'`, taskID).Scan(&left)
	if left == 0 {
		r.a.db.Exec(`UPDATE tasks SET state='done', message='', finished_at=now() WHERE id=$1 AND state='review'`, taskID)
	}
}

// rejectAllReviews is used before Undo and when a task record is removed.
func (r *TaskRunner) rejectAllReviews(taskID int64) {
	acts, _ := r.actions(taskID, "review")
	for _, a := range acts {
		r.rejectJoin(taskID, a)
	}
}

// GET  /admin/tasks/{id}/actions/{aid}/preview  the joined video waiting for review
// POST /admin/tasks/{id}/actions/{aid}/{verb}   verb: approve | reject   (aid 0 = all waiting)
func (a *App) handleReview(w http.ResponseWriter, r *http.Request) {
	id, aid := pathID(r, "id"), pathID(r, "aid")
	t, err := a.tasks.load(id)
	if err != nil {
		jsonErr(w, 404, "task not found")
		return
	}
	if r.Method == http.MethodGet {
		act, err := a.tasks.actionByID(id, aid)
		p := ""
		if err == nil {
			p = paramStr(act.Undo, "review")
		}
		if p == "" || !exists(p) {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, p)
		return
	}
	verb := r.PathValue("verb")
	if verb != "approve" && verb != "reject" {
		jsonErr(w, 404, "not found")
		return
	}
	var list []*actRow
	if aid == 0 {
		list, _ = a.tasks.actions(id, "review", "committing")
	} else if act, err := a.tasks.actionByID(id, aid); err == nil && (act.State == "review" || act.State == "committing") {
		list = []*actRow{act}
	}
	if len(list) == 0 {
		jsonErr(w, 409, "nothing waits for a decision")
		return
	}
	done, failed := 0, []string{}
	var convert []int64
	for _, act := range list {
		if act.Kind != actJoinVideos {
			continue
		}
		if verb == "reject" {
			a.tasks.rejectJoin(id, act)
			done++
			continue
		}
		if err := a.tasks.approveJoin(t, act); err == nil && act.Params["convert"] == true {
			convert = append(convert, act.MediaID)
			done++
			continue
		} else if err != nil {
			failed = append(failed, err.Error())
			a.db.Exec(`UPDATE task_actions SET error=$2 WHERE id=$1`, act.ID, err.Error())
			continue
		}
		done++
	}
	if len(convert) > 0 {
		a.tasks.followUpConvert(t.LibID, convert)
	}
	writeJSON(w, 200, map[string]any{"done": done, "failed": failed, "convert": len(convert)})
}

// GET /admin/tasks/{id}/actions/{aid}/hls/{sid}/{file}: the joined video under review, converted
// on the fly (3 / 1.5 Mbps) for browsers that can't play the file itself.
func (a *App) handleReviewHLS(w http.ResponseWriter, r *http.Request) {
	id, aid := pathID(r, "id"), pathID(r, "aid")
	sid := r.PathValue("sid")
	if !sidRe.MatchString(sid) {
		http.Error(w, "bad session", 400)
		return
	}
	act, err := a.tasks.actionByID(id, aid)
	p := ""
	if err == nil {
		p = paramStr(act.Undo, "review")
	}
	if p == "" || !exists(p) {
		http.NotFound(w, r)
		return
	}
	a.serveHLS(w, r, -aid, sid, r.PathValue("file"), p)
}

// followUpConvert starts a Video optimiser task for joined videos browsers can't play
// (only those; size and bitrate are left alone). It runs by itself and can be undone.
func (r *TaskRunner) followUpConvert(libID int, ids []int64) {
	if len(ids) == 0 {
		return
	}
	params := map[string]any{"ids": ids, "compat_only": true, "video_height": "1080", "video_mbps": "15", "video_when": "needed"}
	pj, _ := json.Marshal(params)
	var tid int64
	if err := r.a.db.QueryRow(`INSERT INTO tasks (plugin, library_id, folder_id, params, state, created_by, auto_run)
		VALUES ('video-optimizer', $1, NULL, $2, 'planning', 'tool: video-join', TRUE) RETURNING id`, libID, pj).Scan(&tid); err != nil {
		return
	}
	go r.plan(tid)
}
