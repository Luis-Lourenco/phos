package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// PHOS_QDIR=dir go test -run TestMeasureDir -v: prints the picture measures of every video there.
func TestMeasureDir(t *testing.T) {
	dir := os.Getenv("PHOS_QDIR")
	if dir == "" {
		t.Skip("PHOS_QDIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.*"))
	for _, f := range files {
		q, err := measureVideo(context.Background(), "ffmpeg", f, 6, 6)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%-22s frames=%d %dx%d lines=%.0f blocks=%.2f\n", filepath.Base(f), q.Frames, q.Width, q.Height, q.RealLines, q.Blocks)
	}
}
