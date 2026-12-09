// transcode.go: ffmpeg arguments per HWACCEL (QSV, VA-API, V4L2, CPU) and direct streaming.

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type qualityPreset struct {
	Height int
	VBitK  int
	ABitK  int
	Label  string
}

var presets = map[string]qualityPreset{
	"3m":  {720, 3000, 128, "3 Mbps · 720p"},
	"1m5": {480, 1500, 96, "1.5 Mbps · 480p"},
}

func directPlayable(name, vcodec string) bool {
	n := strings.ToLower(name)
	okContainer := strings.HasSuffix(n, ".mp4") || strings.HasSuffix(n, ".m4v") || strings.HasSuffix(n, ".webm") || strings.HasSuffix(n, ".mov")
	okCodec := vcodec == "h264" || vcodec == "vp8" || vcodec == "vp9" || vcodec == "av1" || vcodec == ""
	return okContainer && okCodec
}

func scaleExpr(h int) string {
	return fmt.Sprintf("scale=-2:'trunc(min(%d,ih)/2)*2'", h)
}

// ffmpegInputArgs builds everything up to (not including) the output format.
func (a *App) ffmpegInputArgs(mode, src string, start float64, p qualityPreset) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	vb := strconv.Itoa(p.VBitK) + "k"
	bufsize := strconv.Itoa(p.VBitK*2) + "k"
	var vf, venc []string
	switch mode {
	case "qsv":
		args = append(args, "-init_hw_device", "vaapi=va:"+a.cfg.RenderDevice, "-init_hw_device", "qsv=qs@va", "-filter_hw_device", "qs")
		vf = []string{"-vf", scaleExpr(p.Height) + ",format=nv12,hwupload=extra_hw_frames=64"}
		venc = []string{"-c:v", "h264_qsv", "-preset", "veryfast"}
	case "vaapi":
		args = append(args, "-vaapi_device", a.cfg.RenderDevice)
		vf = []string{"-vf", scaleExpr(p.Height) + ",format=nv12,hwupload"}
		venc = []string{"-c:v", "h264_vaapi"}
	case "v4l2m2m":
		vf = []string{"-vf", scaleExpr(p.Height) + ",format=yuv420p"}
		venc = []string{"-c:v", "h264_v4l2m2m"}
	default:
		vf = []string{"-vf", scaleExpr(p.Height) + ",format=yuv420p"}
		venc = []string{"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "main"}
	}
	if start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 2, 64))
	}
	args = append(args, "-i", src, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn")
	args = append(args, vf...)
	args = append(args, venc...)
	args = append(args, "-b:v", vb, "-maxrate", vb, "-bufsize", bufsize, "-g", "48", "-keyint_min", "48",
		"-c:a", "aac", "-b:a", strconv.Itoa(p.ABitK)+"k", "-ac", "2", "-ar", "48000")
	if mode == "none" || mode == "" {
		args = append(args, "-sc_threshold", "0")
	}
	return args
}

// ffmpegArgs: fragmented MP4 to stdout (progressive fallback for API clients).
func (a *App) ffmpegArgs(mode, src string, start float64, p qualityPreset) []string {
	return append(a.ffmpegInputArgs(mode, src, start, p),
		"-movflags", "frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
}

// streamTranscode pipes a fragmented MP4 to the client. If the hardware
// encoder fails before producing output, it retries with libx264.
func (a *App) streamTranscode(w http.ResponseWriter, r *http.Request, src string, start float64, p qualityPreset) {
	select {
	case a.transcodeSlots <- struct{}{}:
		defer func() { <-a.transcodeSlots }()
	case <-time.After(10 * time.Second):
		http.Error(w, "too many transcodes running", http.StatusServiceUnavailable)
		return
	}
	modes := []string{a.cfg.HWAccel}
	if a.cfg.HWAccel != "none" {
		modes = append(modes, "none")
	}
	for i, mode := range modes {
		ok := a.runFFmpeg(w, r, mode, src, start, p, i == len(modes)-1)
		if ok {
			return
		}
		log.Printf("transcode with %s failed, trying next", mode)
	}
}

func (a *App) runFFmpeg(w http.ResponseWriter, r *http.Request, mode, src string, start float64, p qualityPreset, last bool) bool {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, a.cfg.FFmpeg, a.ffmpegArgs(mode, src, start, p)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return true
	}
	if err := cmd.Start(); err != nil {
		if last {
			http.Error(w, "ffmpeg: "+err.Error(), 500)
		}
		return false
	}
	buf := make([]byte, 64*1024)
	n, rerr := io.ReadAtLeast(out, buf, 1)
	if n == 0 {
		cmd.Wait()
		log.Printf("ffmpeg (%s) produced no output: %v %s", mode, rerr, firstLine(stderr.String()))
		if last {
			http.Error(w, "transcode failed", 500)
		}
		return false
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	w.Write(buf[:n])
	flusher, _ := w.(http.Flusher)
	for {
		n, err := out.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			break
		}
	}
	cancel()
	cmd.Wait()
	return true
}
