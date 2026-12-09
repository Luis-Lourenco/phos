// vquality.go: measures how good a video's picture really is, from a few frames.
//
// Two measures, both on grey frames at the video's own size (up to 1920 px wide):
//
//   - real detail: how fine the finest detail in the picture is. Rows and columns go through
//     an FFT; a sharp picture still has energy close to the finest step the frame can hold,
//     while a blurry one, or a small video blown up (480p saved as 1080p), has almost nothing
//     above a lower frequency. That frequency × the frame's shorter side = the picture's real
//     size in lines (a 360p video enlarged to 1080p measures about 360).
//   - blocks: compression blocks. Codecs work in 8×8 squares; when a video has too few bits,
//     the squares' edges show. Compares the jumps across 8-pixel borders with the jumps inside
//     the squares: about 1.0 for a clean picture, 1.4 and more when blocks are visible.
//
// Almost flat frames (black, fades, a wall) say nothing and are skipped.

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"time"
)

type grayFrame struct {
	w, h int
	px   []byte
}

// grabGray decodes one frame at `at` seconds as a grey picture (up to 1920 px wide).
func grabGray(ctx context.Context, ffmpeg, p string, at float64) (*grayFrame, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", p, "-frames:v", "1", "-an", "-sn",
		"-vf", "scale='min(iw,1920)':-2:flags=area,format=gray", "-f", "image2pipe", "-c:v", "pgm", "-"}
	out, err := exec.CommandContext(ctx, ffmpeg, args...).Output()
	if err != nil {
		return nil, err
	}
	return parsePGM(out)
}

func parsePGM(b []byte) (*grayFrame, error) {
	r := bufio.NewReader(bytes.NewReader(b))
	var magic string
	var w, h, max int
	if _, err := fmt.Fscan(r, &magic, &w, &h, &max); err != nil || magic != "P5" || max != 255 {
		return nil, fmt.Errorf("not a grey frame")
	}
	r.ReadByte() // the single white-space after the header
	if w < 32 || h < 32 || w*h > 1<<24 {
		return nil, fmt.Errorf("odd frame size %dx%d", w, h)
	}
	px := make([]byte, w*h)
	if _, err := io.ReadFull(r, px); err != nil {
		return nil, fmt.Errorf("short frame")
	}
	return &grayFrame{w, h, px}, nil
}

// activity is the average jump between neighbouring pixels (0 = flat).
func (f *grayFrame) activity() float64 {
	var sum float64
	n := 0
	for y := 1; y < f.h; y += 2 {
		row, up := f.px[y*f.w:], f.px[(y-1)*f.w:]
		for x := 1; x < f.w; x++ {
			sum += math.Abs(float64(row[x])-float64(row[x-1])) + math.Abs(float64(row[x])-float64(up[x]))
			n++
		}
	}
	return sum / float64(n)
}

// blockiness compares the jumps across 8-pixel borders with the jumps inside the squares.
func (f *grayFrame) blockiness() float64 {
	var edge, inner float64
	var ne, ni int
	add := func(d float64, pos int) {
		switch pos % 8 {
		case 0:
			edge += d
			ne++
		case 3, 4, 5:
			inner += d
			ni++
		}
	}
	for y := 0; y < f.h; y++ {
		row := f.px[y*f.w:]
		for x := 1; x < f.w; x++ {
			add(math.Abs(float64(row[x])-float64(row[x-1])), x)
		}
	}
	for y := 1; y < f.h; y++ {
		row, up := f.px[y*f.w:], f.px[(y-1)*f.w:]
		for x := 0; x < f.w; x++ {
			add(math.Abs(float64(row[x])-float64(up[x])), y)
		}
	}
	if ne == 0 || ni == 0 || inner < 1e-9 {
		return 1
	}
	return (edge / float64(ne)) / (inner / float64(ni))
}

// fft is an in-place radix-2 FFT (len must be a power of two).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for start := 0; start < n; start += size {
			cr, ci := 1.0, 0.0
			for k := 0; k < size/2; k++ {
				a, b := start+k, start+k+size/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a] += tr
				im[a] += ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// spectrum: average power per frequency (bin k = k/n cycles per pixel, up to n/2) of the
// rows and columns of a centred n×n window.
func (f *grayFrame) spectrum(n int) []float64 {
	pow := make([]float64, n/2)
	win := make([]float64, n)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
	}
	re, im := make([]float64, n), make([]float64, n)
	x0, y0 := (f.w-n)/2, (f.h-n)/2
	line := func(get func(i int) float64) {
		var mean float64
		for i := 0; i < n; i++ {
			mean += get(i)
		}
		mean /= float64(n)
		for i := 0; i < n; i++ {
			re[i], im[i] = (get(i)-mean)*win[i], 0
		}
		fft(re, im)
		for k := 1; k < n/2; k++ {
			pow[k] += re[k]*re[k] + im[k]*im[k]
		}
	}
	for y := y0; y < y0+n; y += 2 {
		row := f.px[y*f.w+x0:]
		line(func(i int) float64 { return float64(row[i]) })
	}
	for x := x0; x < x0+n; x += 2 {
		xx := x
		line(func(i int) float64 { return float64(f.px[(y0+i)*f.w+xx]) })
	}
	return pow
}

// detailDrop: how far (dB) the power may fall below the low frequencies before the picture
// counts as having no more detail there.
const detailDrop = 24.0

// realDetail returns the share (0–1) of the finest possible detail the frame really has.
func (f *grayFrame) realDetail() float64 {
	short := f.w
	if f.h < short {
		short = f.h
	}
	n := 64
	for n*2 <= short && n < 1024 {
		n *= 2
	}
	p := f.spectrum(n)
	const bands = 20
	level := make([]float64, bands)
	for b := 0; b < bands; b++ {
		lo, hi := b*len(p)/bands, (b+1)*len(p)/bands
		if lo < 1 {
			lo = 1
		}
		var s float64
		for k := lo; k < hi; k++ {
			s += p[k]
		}
		if hi > lo {
			level[b] = s / float64(hi-lo)
		}
	}
	ref := (level[2] + level[3]) / 2 // 0.1–0.2 of the finest step
	if ref <= 0 {
		return 1
	}
	for b := 4; b < bands; b++ {
		if 10*math.Log10(level[b]/ref+1e-12) < -detailDrop {
			return float64(b) / bands // detail ends where this band starts
		}
	}
	return 1
}

type videoQuality struct {
	Frames    int     `json:"frames"`     // frames that said something
	Width     int     `json:"w"`          // decoded frame size (up to 1920 wide)
	Height    int     `json:"h"`          //
	RealLines float64 `json:"real_lines"` // the picture's real detail, in lines of the shorter side
	Blocks    float64 `json:"blocks"`     // median blockiness (1 = clean)
}

// measureVideo samples n frames spread over the video.
func measureVideo(ctx context.Context, ffmpeg, p string, dur float64, n int) (*videoQuality, error) {
	if n < 1 {
		n = 1
	}
	q := &videoQuality{}
	var lines, blocks []float64
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		at := 0.0
		if dur > 1 {
			at = dur * (float64(i) + 0.5) / float64(n)
		}
		f, err := grabGray(ctx, ffmpeg, p, at)
		if err != nil {
			continue
		}
		q.Width, q.Height = f.w, f.h
		if f.activity() < 1.0 { // flat: black, fades, a wall
			continue
		}
		short := math.Min(float64(f.w), float64(f.h))
		lines = append(lines, short*f.realDetail())
		blocks = append(blocks, f.blockiness())
	}
	q.Frames = len(lines)
	q.RealLines, q.Blocks = median(lines), median(blocks)
	return q, nil
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
