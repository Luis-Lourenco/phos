// media.go: media details, originals with range requests, and thumbnails.

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var photoExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true}
var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".avi": true, ".webm": true,
	".mts": true, ".m2ts": true, ".ts": true, ".3gp": true, ".wmv": true, ".mpg": true, ".mpeg": true, ".flv": true}

func mediaKind(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if photoExts[ext] {
		return "photo"
	}
	if videoExts[ext] {
		return "video"
	}
	return ""
}

func qualityClass(w, h int) string {
	s := w
	if h < s {
		s = h
	}
	switch {
	case s <= 0:
		return ""
	case s >= 2000:
		return "4K"
	case s >= 1000:
		return "FHD"
	case s >= 700:
		return "HD"
	default:
		return "SD"
	}
}

type ProbeResult struct {
	Width, Height int
	Duration      float64
	VCodec        string
	ACodec        string
	Bitrate       int64
}

func probeVideo(ctx context.Context, ffprobe, path string) (*ProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json",
		"-show_streams", "-show_format", path).Output()
	if err != nil {
		return nil, err
	}
	var data struct {
		Streams []struct {
			CodecType    string            `json:"codec_type"`
			CodecName    string            `json:"codec_name"`
			Width        int               `json:"width"`
			Height       int               `json:"height"`
			Tags         map[string]string `json:"tags"`
			SideDataList []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &data); err != nil {
		return nil, err
	}
	r := &ProbeResult{}
	r.Duration, _ = strconv.ParseFloat(data.Format.Duration, 64)
	r.Bitrate, _ = strconv.ParseInt(data.Format.BitRate, 10, 64)
	for _, s := range data.Streams {
		if s.CodecType == "video" && r.VCodec == "" && s.CodecName != "mjpeg" && s.CodecName != "png" {
			r.VCodec, r.Width, r.Height = s.CodecName, s.Width, s.Height
			rot := 0.0
			if v, ok := s.Tags["rotate"]; ok {
				rot, _ = strconv.ParseFloat(v, 64)
			}
			for _, sd := range s.SideDataList {
				if sd.Rotation != 0 {
					rot = sd.Rotation
				}
			}
			if int(rot)%180 != 0 {
				r.Width, r.Height = r.Height, r.Width
			}
		}
		if s.CodecType == "audio" && r.ACodec == "" {
			r.ACodec = s.CodecName
		}
	}
	return r, nil
}

// Thumbnail size (longest side, px) and JPEG quality. The grid shows them at
// ~100–220 px, so 320 px stays sharp on phone/retina screens while keeping
// each file around 10–20 KB. Override with THUMB_SIZE / THUMB_QUALITY.
var (
	thumbMax     = 400
	thumbQuality = 72
	thumbFormat  = "webp" // webp | jpeg (webp falls back to jpeg when ffmpeg lacks libwebp)
	ffmpegBin    = "ffmpeg"
	ffprobeBin   = "ffprobe"
)

func thumbExt() string {
	if thumbFormat == "webp" {
		return ".webp"
	}
	return ".jpg"
}

func thumbBase(dataDir string, id int64) string {
	return filepath.Join(dataDir, "thumbs", fmt.Sprintf("%02x", id%256), strconv.FormatInt(id, 10))
}

// thumbPath is where a new thumbnail is written (current format).
func thumbPath(dataDir string, id int64) string { return thumbBase(dataDir, id) + thumbExt() }

// findThumb returns an existing thumbnail in any format, or "".
func findThumb(dataDir string, id int64) string {
	base := thumbBase(dataDir, id)
	for _, ext := range []string{thumbExt(), ".webp", ".jpg"} {
		if st, err := os.Stat(base + ext); err == nil && st.Size() > 0 {
			return base + ext
		}
	}
	return ""
}

func removeThumb(dataDir string, id int64) {
	base := thumbBase(dataDir, id)
	os.Remove(base + ".webp")
	os.Remove(base + ".jpg")
}

// detectWebP switches to JPEG when this ffmpeg can't encode WebP.
func detectWebP(ffmpeg string) {
	ffmpegBin = ffmpeg
	if thumbFormat != "webp" {
		return
	}
	out, err := exec.Command(ffmpeg, "-hide_banner", "-encoders").Output()
	if err != nil || !bytes.Contains(out, []byte("libwebp")) {
		thumbFormat = "jpeg"
	}
}

// makePhotoThumb decodes JPEG/PNG/GIF in Go (honouring EXIF orientation) and
// falls back to ffmpeg for anything Go can't decode (WebP, BMP, odd JPEGs).
func makePhotoThumb(ctx context.Context, ffmpeg, src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := goPhotoThumb(src, dst); err == nil {
		return nil
	}
	return ffmpegThumb(ctx, ffmpeg, src, dst, -1)
}

func goPhotoThumb(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 128*1024)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	orient := 1
	if len(head) > 2 && head[0] == 0xFF && head[1] == 0xD8 {
		orient = jpegOrientation(head)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return err
	}
	if cfg.Width*cfg.Height > 120_000_000 {
		return fmt.Errorf("image too large for in-process decode")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	th := downscale(img, thumbMax)
	th = applyOrientation(th, orient)
	return writeThumb(dst, th)
}

// writeThumb saves the image as WebP (through ffmpeg) or JPEG.
func writeThumb(dst string, img *image.RGBA) error {
	if thumbFormat == "webp" {
		if err := writeWebP(dst, img); err == nil {
			return nil
		}
	}
	return writeJPEG(dst, img)
}

func writeWebP(dst string, img *image.RGBA) error {
	b := img.Bounds()
	tmp := dst + ".tmp.webp"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegBin, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", b.Dx(), b.Dy()), "-i", "pipe:0",
		"-frames:v", "1", "-c:v", "libwebp", "-quality", strconv.Itoa(thumbQuality), "-compression_level", "4",
		"-preset", "photo", tmp)
	cmd.Stdin = bytes.NewReader(img.Pix)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("webp: %v %s", err, firstLine(stderr.String()))
	}
	return os.Rename(tmp, dst)
}

func writeJPEG(dst string, img image.Image) error {
	if strings.HasSuffix(dst, ".webp") {
		dst = strings.TrimSuffix(dst, ".webp") + ".jpg"
	}
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(out, img, &jpeg.Options{Quality: thumbQuality}); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// ffmpegThumb grabs a frame (videos: at `at` seconds; images: at < 0).
func ffmpegThumb(ctx context.Context, ffmpeg, src, dst string, at float64) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if at >= 0 {
		args = append(args, "-ss", strconv.FormatFloat(at, 'f', 2, 64))
	}
	tmp := dst + ".tmp" + filepath.Ext(dst)
	args = append(args, "-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos", thumbMax, thumbMax))
	if strings.HasSuffix(dst, ".webp") {
		args = append(args, "-c:v", "libwebp", "-quality", strconv.Itoa(thumbQuality), "-preset", "photo", tmp)
	} else {
		args = append(args, "-q:v", strconv.Itoa(ffmpegQ()), tmp)
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("unreadable or damaged file (%s)", firstLine(stderr.String()))
	}
	if st, err := os.Stat(tmp); err != nil || st.Size() == 0 {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg produced no frame")
	}
	return os.Rename(tmp, dst)
}

// ffmpegQ maps JPEG quality (1–100) to ffmpeg's -q:v scale (2 best … 31 worst).
func ffmpegQ() int {
	q := 2 + (100-thumbQuality)/8
	if q < 2 {
		q = 2
	}
	if q > 31 {
		q = 31
	}
	return q
}

func makeVideoThumb(ctx context.Context, ffmpeg, src, dst string, duration float64) error {
	at := 1.0
	if duration > 0 {
		at = duration * 0.1
		if at > 30 {
			at = 30
		}
	}
	if err := ffmpegThumb(ctx, ffmpeg, src, dst, at); err == nil {
		return nil
	}
	return ffmpegThumb(ctx, ffmpeg, src, dst, 0)
}

// downscale resizes so the longest side is at most max, averaging every
// source pixel that falls into each output pixel (box filter), so large
// photos stay crisp instead of aliased or soft.
func downscale(src image.Image, max int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if sw > max || sh > max {
		if sw >= sh {
			dw, dh = max, int(float64(sh)*float64(max)/float64(sw)+0.5)
		} else {
			dw, dh = int(float64(sw)*float64(max)/float64(sh)+0.5), max
		}
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	ycc, isYCC := src.(*image.YCbCr)
	rgba, isRGBA := src.(*image.RGBA)
	nrgba, isNRGBA := src.(*image.NRGBA)
	// Cap the samples per axis so huge images stay fast (still >= 2x2 per output pixel).
	fx := float64(sw) / float64(dw)
	fy := float64(sh) / float64(dh)
	stepX, stepY := 1, 1
	if fx > 8 {
		stepX = int(fx / 8)
	}
	if fy > 8 {
		stepY = int(fy / 8)
	}
	for y := 0; y < dh; y++ {
		y0 := b.Min.Y + int(float64(y)*fy)
		y1 := b.Min.Y + int(float64(y+1)*fy)
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > b.Max.Y {
			y1 = b.Max.Y
		}
		for x := 0; x < dw; x++ {
			x0 := b.Min.X + int(float64(x)*fx)
			x1 := b.Min.X + int(float64(x+1)*fx)
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > b.Max.X {
				x1 = b.Max.X
			}
			var r, g, bl, n uint32
			for py := y0; py < y1; py += stepY {
				for px := x0; px < x1; px += stepX {
					switch {
					case isYCC:
						yi := ycc.YOffset(px, py)
						ci := ycc.COffset(px, py)
						cr, cg, cb := color.YCbCrToRGB(ycc.Y[yi], ycc.Cb[ci], ycc.Cr[ci])
						r += uint32(cr)
						g += uint32(cg)
						bl += uint32(cb)
					case isRGBA:
						i := rgba.PixOffset(px, py)
						r += uint32(rgba.Pix[i])
						g += uint32(rgba.Pix[i+1])
						bl += uint32(rgba.Pix[i+2])
					case isNRGBA:
						i := nrgba.PixOffset(px, py)
						r += uint32(nrgba.Pix[i])
						g += uint32(nrgba.Pix[i+1])
						bl += uint32(nrgba.Pix[i+2])
					default:
						cr, cg, cb, _ := src.At(px, py).RGBA()
						r += cr >> 8
						g += cg >> 8
						bl += cb >> 8
					}
					n++
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(r / n)
			dst.Pix[i+1] = uint8(g / n)
			dst.Pix[i+2] = uint8(bl / n)
			dst.Pix[i+3] = 255
		}
	}
	return dst
}

// jpegOrientation reads the EXIF orientation tag (1..8) from a JPEG header.
func jpegOrientation(b []byte) int {
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xDA || size < 2 {
			return 1
		}
		if marker == 0xE1 && i+4+size-2 <= len(b) {
			seg := b[i+4 : i+2+size]
			if len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
				return tiffOrientation(seg[6:])
			}
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off:]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

func applyOrientation(src *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	if o >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			si := src.PixOffset(x, y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

var _ = draw.Draw
