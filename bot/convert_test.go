package main

import (
	"bytes"
	"fmt"
	"mime/multipart"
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

func TestFromFramesKeepsAlpha(t *testing.T) {
	dir := t.TempDir()
	// half-transparent PNG frames, like the site sends on Safari
	if out, err := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red@0.5:s=512x512:d=1,format=rgba", "-frames:v", "5", "-start_number", "0", filepath.Join(dir, "src%03d.png")).CombinedOutput(); err != nil {
		t.Skip("ffmpeg unavailable:", string(out))
	}
	tone := filepath.Join(dir, "tone.wav")
	if out, err := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=440:d=2", tone).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	frames := []*multipart.FileHeader{}
	for i := 0; i < 5; i++ {
		frames = append(frames, header(t, filepath.Join(dir, fmt.Sprintf("src%03d.png", i))))
	}
	webp, ogg, secs, err := fromFrames(dir, frames, []*multipart.FileHeader{header(t, tone)}, "10")
	if err != nil {
		t.Fatal(err)
	}
	if string(webp[12:16]) != "VP8X" || webp[20]&0x10 == 0 {
		t.Fatalf("webp lost its alpha flag")
	}
	if string(ogg[:4]) != "OggS" || secs != 2 {
		t.Fatalf("bad ogg secs=%d", secs)
	}
	if _, _, _, err := fromFrames(dir, []*multipart.FileHeader{header(t, tone)}, []*multipart.FileHeader{header(t, tone)}, "10"); err == nil {
		t.Fatal("accepted a non-image frame")
	}
}

// header turns a file into a multipart part, the way net/http would hand it to us.
func header(t *testing.T, path string) *multipart.FileHeader {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	p, _ := w.CreateFormFile("f", filepath.Base(path))
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p.Write(b)
	w.Close()
	form, err := multipart.NewReader(&body, w.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	return form.File["f"][0]
}
