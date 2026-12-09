// plug_quality.go: the "Low-quality video finder" tool. Finds videos that look bad and moves
// them into a "Low quality" album, so they're out of the way (and easy to look through,
// delete or keep). Everything can be undone.
//
// A video is flagged for any of these (the limits depend on Strictness):
//
//   - low resolution: the file itself is small (e.g. 320×240 from an old phone);
//   - few bits for its size: so little data per pixel that it can't look good
//     (newer codecs such as HEVC get credit for doing more with less);
//   - blocky: compression squares show in the picture (see vquality.go);
//   - blurry or enlarged: the picture has much less real detail than the file's size,
//     e.g. a 360p video saved as 1080p, or out of focus throughout.
//
// The last two look at the picture (a few frames per video). Their results are kept in
// video_checks, so a second run (e.g. with another strictness) is quick.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type qualityFinder struct{}

func (qualityFinder) Info() PluginInfo {
	return PluginInfo{
		ID: "video-quality", Name: "Low-quality video finder", Version: "1.0", Source: "builtin",
		Description: "Finds low-quality videos (small, blocky, blurry, or enlarged from a smaller video) and moves them into a Low quality album. You see each one and why before anything moves.",
		Params: []PluginParam{
			{Key: "strictness", Label: "Strictness", Type: "select", Default: "normal", Options: []string{"relaxed", "normal", "strict"},
				Help: "Relaxed finds only the really bad ones. Strict also finds 480p videos and slightly soft or blocky ones."},
			{Key: "picture", Label: "Look at the picture", Type: "bool", Default: true,
				Help: "Checks a few frames of each video for blocks and blur (about a second or two per video, remembered for next time). Off: only size and bitrate."},
			{Key: "folder", Label: "Album name", Type: "text", Default: "Low quality"},
			{Key: "where", Label: "Where the album goes", Type: "select", Default: "each", Options: []string{"each", "one"},
				Help: "Inside each video's own album, or one album at the top of the library."},
		},
	}
}

type qualityLimits struct {
	minShort  int     // smallest shorter side (px)
	minBPP    float64 // bits per pixel per frame (H.264 terms)
	maxBlocks float64
	minLines  float64 // real detail
}

func limitsFor(s string) qualityLimits {
	switch s {
	case "relaxed":
		return qualityLimits{minShort: 240, minBPP: 0.012, maxBlocks: 1.6, minLines: 340}
	case "strict":
		return qualityLimits{minShort: 576, minBPP: 0.04, maxBlocks: 1.2, minLines: 560}
	}
	return qualityLimits{minShort: 360, minBPP: 0.022, maxBlocks: 1.35, minLines: 420}
}

// codecFactor: how much more picture a codec gets from the same bits than H.264.
func codecFactor(c string) float64 {
	switch strings.ToLower(c) {
	case "hevc", "h265", "vp9", "av1":
		return 1.6
	case "mpeg4", "msmpeg4v1", "msmpeg4v2", "msmpeg4v3", "h263", "wmv1", "wmv2", "wmv3", "flv1", "mpeg1video", "mpeg2video", "mjpeg", "cinepak":
		return 0.6
	}
	return 1
}

var oldCodecs = map[string]string{"mpeg4": "MPEG-4 Part 2", "h263": "H.263", "msmpeg4v1": "MS-MPEG4", "msmpeg4v2": "MS-MPEG4",
	"msmpeg4v3": "DivX 3", "wmv1": "WMV", "wmv2": "WMV", "wmv3": "WMV", "flv1": "Flash video", "mpeg1video": "MPEG-1", "cinepak": "Cinepak"}

// qualityReasons returns why a video counts as low quality (empty = fine) as short codes
// the web app words: "lowres", "bits", "blocky", "soft". `facts` holds what was measured.
func qualityReasons(m scopeMedia, q *videoQuality, lim qualityLimits) (reasons []string, facts map[string]any) {
	facts = map[string]any{}
	short := m.Width
	if m.Height < short {
		short = m.Height
	}
	if m.Width > 0 && m.Height > 0 {
		facts["w"], facts["h"] = m.Width, m.Height
		if short < lim.minShort {
			reasons = append(reasons, "lowres")
		}
	}
	if m.Bitrate > 0 && m.Width > 0 && m.Height > 0 && m.Duration >= 2 {
		vbits := float64(m.Bitrate)
		if m.ACod != "" {
			vbits -= 128_000 // the sound's share, roughly
		}
		facts["mbps"] = math.Round(float64(m.Bitrate)/1e5) / 10
		// 30 frames per second assumed; most phone videos are 25–30.
		bpp := vbits / (float64(m.Width*m.Height) * 30) * codecFactor(m.VCodec)
		if vbits > 0 && bpp < lim.minBPP && short >= 240 {
			reasons = append(reasons, "bits")
		}
	}
	if q != nil && q.Frames > 0 {
		facts["blocks"] = math.Round(q.Blocks*100) / 100
		if q.Blocks >= lim.maxBlocks {
			reasons = append(reasons, "blocky")
		}
		// Big videos are looked at 1920 wide: give the real detail in the file's own lines.
		dShort := math.Min(float64(q.Width), float64(q.Height))
		real := q.RealLines
		if dShort > 0 && short > 0 {
			real = q.RealLines * float64(short) / dShort
		}
		facts["detail"] = math.Round(real/10) * 10
		if real < lim.minLines && q.RealLines < 0.7*dShort {
			reasons = append(reasons, "soft")
		}
	}
	if name, ok := oldCodecs[strings.ToLower(m.VCodec)]; ok {
		facts["codec"] = name
	}
	// Few bits alone isn't proof when the picture was looked at and looks fine: simple scenes
	// need few bits. Then it counts only together with blocks or blur.
	if q != nil && q.Frames > 0 && len(reasons) == 1 && reasons[0] == "bits" {
		reasons = nil
	}
	return reasons, facts
}

// cachedQuality returns the stored picture measures for a file, if the file hasn't changed.
func (a *App) cachedQuality(m scopeMedia) *videoQuality {
	var raw []byte
	if err := a.db.QueryRow(`SELECT result FROM video_checks WHERE media_id=$1 AND size=$2 AND mtime=$3 AND version=$4`,
		m.ID, m.Size, m.Mtime, vqVersion).Scan(&raw); err != nil {
		return nil
	}
	var q videoQuality
	if json.Unmarshal(raw, &q) != nil {
		return nil
	}
	return &q
}

func (a *App) storeQuality(m scopeMedia, q *videoQuality) {
	raw, _ := json.Marshal(q)
	a.db.Exec(`INSERT INTO video_checks (media_id, size, mtime, version, result) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (media_id) DO UPDATE SET size=EXCLUDED.size, mtime=EXCLUDED.mtime, version=EXCLUDED.version, result=EXCLUDED.result, checked_at=now()`,
		m.ID, m.Size, m.Mtime, vqVersion, raw)
}

// vqVersion changes when the measures change, so old results are measured again.
const vqVersion = 1

func (qualityFinder) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	lim := limitsFor(p.Str("strictness"))
	folderName := strings.TrimSpace(p.Str("folder"))
	if folderName == "" {
		folderName = "Low quality"
	}
	if !validFileName(folderName) {
		return nil, fmt.Errorf("%q can't be used as an album name", folderName)
	}
	one := p.Str("where") == "one"
	_, hasPicture := p.Params["picture"]
	picture := p.Bool("picture") || !hasPicture

	all, err := p.Media(ctx)
	if err != nil {
		return nil, err
	}
	want := map[int64]bool{}
	for _, id := range paramIDs(p.Params, "videos") {
		want[id] = true
	}
	inLowQ := func(rel string) bool {
		for _, seg := range strings.Split(path.Dir(rel), "/") {
			if strings.EqualFold(seg, folderName) {
				return true
			}
		}
		return false
	}
	var vids []scopeMedia
	for _, m := range all {
		if m.Kind != "video" || inLowQ(m.Rel) || (len(want) > 0 && !want[m.ID]) {
			continue
		}
		vids = append(vids, m)
	}

	// Look at the pictures, a few videos at a time.
	results := make([]*videoQuality, len(vids))
	if picture {
		workers := runtime.NumCPU() / 2
		workers = clampInt(workers, 1, 4)
		var wg sync.WaitGroup
		var mu sync.Mutex
		done := 0
		next := make(chan int)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range next {
					m := vids[i]
					q := p.App.cachedQuality(m)
					if q == nil {
						n := clampInt(int(m.Duration/3), 3, 8)
						if mq, err := measureVideo(ctx, p.App.cfg.FFmpeg, m.Abs, m.Duration, n); err == nil {
							q = mq
							p.App.storeQuality(m, q)
						}
					}
					results[i] = q
					mu.Lock()
					done++
					p.Progress(done, len(vids))
					mu.Unlock()
				}
			}()
		}
		for i := range vids {
			if ctx.Err() != nil {
				break
			}
			next <- i
		}
		close(next)
		wg.Wait()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	// Where each flagged video goes. Names already used there (on disk) are kept clear.
	taken := map[string]map[string]bool{}
	takenIn := func(pathID int64, dir string) map[string]bool {
		k := fmt.Sprint(pathID, "|", dir)
		if t, ok := taken[k]; ok {
			return t
		}
		t := map[string]bool{}
		if ents, err := os.ReadDir(filepath.Join(p.Lib.Root(pathID), filepath.FromSlash(dir))); err == nil {
			for _, e := range ents {
				t[strings.ToLower(e.Name())] = true
			}
		}
		taken[k] = t
		return t
	}
	var acts []*Action
	for i, m := range vids {
		reasons, facts := qualityReasons(m, results[i], lim)
		if len(reasons) == 0 {
			continue
		}
		dir := folderName
		if !one {
			if d := path.Dir(m.Rel); d != "." && d != "" {
				dir = path.Join(d, folderName)
			}
		}
		ext := path.Ext(m.Name)
		name := uniqueIn(takenIn(m.PathID, dir), strings.TrimSuffix(m.Name, ext), ext)
		takenIn(m.PathID, dir)[strings.ToLower(name)] = true
		acts = append(acts, &Action{Kind: actMoveMedia, MediaID: m.ID, Before: m.Rel, After: path.Join(dir, name),
			Params:     map[string]any{"folder_id": 0, "path_id": m.PathID, "dir": dir, "name": name, "why": reasons, "facts": facts},
			SizeBefore: m.Size, SizeAfter: m.Size})
	}
	p.Progress(len(vids), len(vids))
	return acts, nil
}
