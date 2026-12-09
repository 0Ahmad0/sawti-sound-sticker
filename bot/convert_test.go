package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestConvert(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.mp4")
	// 3s colour video with a tone, like the site exports
	if out, err := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=512x512:d=3", "-f", "lavfi", "-i", "sine=f=440:d=3", "-shortest", in).CombinedOutput(); err != nil {
		t.Skip("ffmpeg unavailable:", string(out))
	}
	webp, ogg, secs, err := convert(dir, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(webp) == 0 || len(webp) > maxSticker || string(webp[8:12]) != "WEBP" {
		t.Fatalf("bad webp, %d bytes", len(webp))
	}
	if string(ogg[:4]) != "OggS" || secs != 3 {
		t.Fatalf("bad ogg: %q secs=%d", ogg[:4], secs)
	}
	os.WriteFile("/tmp/claude-0/s/043927779612/scratchpad/s.webp", webp, 0o644)
}
