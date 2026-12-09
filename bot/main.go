// Sound-sticker bot: the site POSTs a short video; we convert it with ffmpeg to
// animated WebP + Ogg/Opus and post it to a WhatsApp group as a sound sticker
// (StickerMessage with audioMessage, field 26). Users then save it from the group.
//
// whatsmeow is an unofficial client: run it on a dedicated number, not your personal one.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
	"rsc.io/qr"
)

const (
	maxUpload  = 30 << 20 // frames + audio from the site (PNG frames on Safari are big)
	maxFrames  = 200
	maxSticker = 1_000_000 // WhatsApp rejects heavier stickers
	maxSeconds = "10"
	cooldown   = 20 * time.Second
)

var (
	cli    *whatsmeow.Client
	group  types.JID
	origin = env("ALLOW_ORIGIN", "*")
	mu     sync.Mutex
	qrCode atomic.Value             // latest login QR, shown on /setup
	last   = map[string]time.Time{} // shortcut: never pruned, fine for thousands of IPs; add cleanup if traffic grows
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	ctx := context.Background()
	db, err := sqlstore.New(ctx, "sqlite", "file:"+env("DB", "bot.db")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", waLog.Noop)
	must(err)
	dev, err := db.GetFirstDevice(ctx)
	must(err)
	cli = whatsmeow.NewClient(dev, waLog.Stdout("wa", "WARN", true))

	http.HandleFunc("/send", handleSend)
	http.HandleFunc("/setup", handleSetup)
	http.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, cli.IsConnected())
	})
	addr := ":" + env("PORT", "8080")
	log.Println("listening on", addr)
	go func() { must(http.ListenAndServe(addr, nil)) }()

	if cli.Store.ID == nil {
		qr, _ := cli.GetQRChannel(ctx)
		must(cli.Connect())
		for e := range qr {
			if e.Event == "code" {
				qrCode.Store(e.Code)
				fmt.Println("امسح الكود من واتساب البوت: الأجهزة المرتبطة ← ربط جهاز")
				qrterminal.GenerateHalfBlock(e.Code, qrterminal.L, os.Stdout)
			} else {
				log.Println("login:", e.Event)
			}
		}
		if cli.Store.ID == nil {
			log.Fatal("QR expired without login; restart and scan again") // hosts like Railway restart us automatically
		}
	} else {
		must(cli.Connect())
	}

	if g := os.Getenv("GROUP_JID"); g != "" {
		group, err = types.ParseJID(g)
		must(err)
	} else {
		time.Sleep(3 * time.Second)
		gs, err := cli.GetJoinedGroups(ctx)
		must(err)
		fmt.Println("GROUP_JID غير محدد. غروبات البوت:")
		for _, g := range gs {
			fmt.Printf("  %s  →  GROUP_JID=%s\n", g.Name, g.JID)
		}
	}

	select {}
}

// handleSetup shows the login QR, then the bot's groups with their JIDs. Guarded by ADMIN_KEY.
func handleSetup(w http.ResponseWriter, r *http.Request) {
	key := os.Getenv("ADMIN_KEY")
	if key == "" || subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("key")), []byte(key)) != 1 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!DOCTYPE html><html dir="rtl" lang="ar"><meta name="viewport" content="width=device-width"><body style="font:18px system-ui;max-width:640px;margin:40px auto;padding:0 16px">`)
	if cli.Store.ID == nil {
		code, _ := qrCode.Load().(string)
		if code == "" {
			fmt.Fprint(w, `<meta http-equiv="refresh" content="3"><p>عم جهّز الكود…</p>`)
			return
		}
		c, err := qr.Encode(code, qr.L)
		if err != nil {
			http.Error(w, "qr", 500)
			return
		}
		c.Scale = 8
		fmt.Fprintf(w, `<meta http-equiv="refresh" content="10"><h2>امسح بواتساب رقم البوت</h2><p>الإعدادات ← الأجهزة المرتبطة ← ربط جهاز</p><img alt="QR" style="width:100%%;max-width:400px" src="data:image/png;base64,%s">`, base64.StdEncoding.EncodeToString(c.PNG()))
		return
	}
	gs, err := cli.GetJoinedGroups(r.Context())
	if err != nil {
		http.Error(w, "groups: "+err.Error(), 502)
		return
	}
	fmt.Fprintf(w, `<h2>البوت مربوط ✓</h2><p>الغروب الحالي: <code>%s</code></p><p>انسخ الـ JID تبع غروبك وحطه بـ GROUP_JID:</p><ul>`, html.EscapeString(group.String()))
	for _, g := range gs {
		fmt.Fprintf(w, `<li>%s<br><code>%s</code></li>`, html.EscapeString(g.Name), html.EscapeString(g.JID.String()))
	}
	fmt.Fprint(w, `</ul>`)
}

func handleSend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		fail(w, 405, "POST only")
		return
	}
	if group.IsEmpty() {
		fail(w, 503, "GROUP_JID not set")
		return
	}
	ip := clientIP(r)
	mu.Lock()
	if time.Since(last[ip]) < cooldown {
		mu.Unlock()
		fail(w, 429, "استنى شوي قبل الملصق الجاي")
		return
	}
	last[ip] = time.Now()
	mu.Unlock()

	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		fail(w, 413, "الملف كبير")
		return
	}
	defer r.MultipartForm.RemoveAll()
	dir, err := os.MkdirTemp("", "stk")
	if err != nil {
		fail(w, 500, "tmp")
		return
	}
	defer os.RemoveAll(dir)

	var webp, ogg []byte
	var secs uint32
	if frames := r.MultipartForm.File["frame"]; len(frames) > 0 {
		webp, ogg, secs, err = fromFrames(dir, frames, r.MultipartForm.File["audio"], r.FormValue("fps"))
	} else if v := r.MultipartForm.File["video"]; len(v) == 1 { // older site versions send a video
		in := filepath.Join(dir, "in")
		if err = savePart(v[0], in); err == nil {
			webp, ogg, secs, err = convert(dir, in)
		}
	} else {
		err = fmt.Errorf("no frames or video")
	}
	if err != nil {
		log.Println("convert:", err)
		fail(w, 422, "ما قدرت جهّز الملصق")
		return
	}
	if err := sendSticker(r.Context(), webp, ogg, secs); err != nil {
		log.Println("send:", err)
		fail(w, 502, "فشل الإرسال للواتساب")
		return
	}
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// fromFrames builds the sticker from the site's transparent frames (WebP or PNG) plus its WAV.
func fromFrames(dir string, frames, audio []*multipart.FileHeader, fpsField string) (webp, ogg []byte, secs uint32, err error) {
	if len(frames) > maxFrames || len(audio) != 1 {
		return nil, nil, 0, fmt.Errorf("bad parts: %d frames, %d audio", len(frames), len(audio))
	}
	fps, _ := strconv.Atoi(fpsField)
	if fps < 1 || fps > 30 {
		fps = 10
	}
	ext := ""
	for i, fh := range frames {
		data, e := readPart(fh)
		if e != nil {
			return nil, nil, 0, e
		}
		kind := sniff(data) // never trust the filename from the browser
		if kind == "" || (ext != "" && kind != ext) {
			return nil, nil, 0, fmt.Errorf("frame %d is not webp/png", i)
		}
		ext = kind
		if e := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d.%s", i, ext)), data, 0o600); e != nil {
			return nil, nil, 0, e
		}
	}
	in := filepath.Join(dir, "audio")
	if err = savePart(audio[0], in); err != nil {
		return
	}
	if webp, err = animWebp(dir, []string{"-framerate", strconv.Itoa(fps), "-i", filepath.Join(dir, "f%03d."+ext)}, ""); err != nil {
		return
	}
	ogg, secs, err = opus(dir, in)
	return
}

// convert makes the sticker from a video (older site versions).
func convert(dir, in string) (webp, ogg []byte, secs uint32, err error) {
	if webp, err = animWebp(dir, []string{"-i", in, "-t", maxSeconds}, "fps=15,"); err != nil {
		return
	}
	ogg, secs, err = opus(dir, in)
	return
}

// animWebp encodes a 512x512 transparent animated WebP, shrinking until it is under 1 MB.
func animWebp(dir string, input []string, vfPrefix string) ([]byte, error) {
	out := filepath.Join(dir, "s.webp")
	for _, side := range []string{"512", "384", "320"} {
		vf := vfPrefix + "scale=" + side + ":" + side + ":force_original_aspect_ratio=decrease,format=rgba,pad=512:512:-1:-1:color=black@0"
		for _, q := range []string{"60", "40", "25"} {
			args := append(append([]string{}, input...), "-vf", vf, "-c:v", "libwebp_anim", "-loop", "0", "-q:v", q, "-an", out)
			if err := ff(args...); err != nil {
				return nil, err
			}
			b, err := os.ReadFile(out)
			if err != nil || len(b) <= maxSticker {
				return b, err
			}
		}
	}
	return nil, fmt.Errorf("webp still over %d bytes", maxSticker)
}

// opus converts any audio to mono 48 kHz Ogg/Opus, the format WhatsApp uses for sticker audio.
func opus(dir, in string) ([]byte, uint32, error) {
	oo := filepath.Join(dir, "a.ogg")
	if err := ff("-i", in, "-t", maxSeconds, "-vn", "-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "48k", oo); err != nil {
		return nil, 0, err
	}
	b, err := os.ReadFile(oo)
	if err != nil {
		return nil, 0, err
	}
	d, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", oo).Output()
	f, _ := strconv.ParseFloat(strings.TrimSpace(string(d)), 64)
	return b, uint32(f + 0.5), nil
}

func sniff(b []byte) string {
	switch {
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "png"
	}
	return ""
}

func readPart(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func savePart(fh *multipart.FileHeader, path string) error {
	b, err := readPart(fh)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func ff(args ...string) error {
	out, err := exec.Command("ffmpeg", append([]string{"-y", "-hide_banner", "-loglevel", "error"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func sendSticker(ctx context.Context, webp, ogg []byte, secs uint32) error {
	img, err := cli.Upload(ctx, webp, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	aud, err := cli.Upload(ctx, ogg, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	msg := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
		URL: proto.String(img.URL), DirectPath: proto.String(img.DirectPath), MediaKey: img.MediaKey,
		FileEncSHA256: img.FileEncSHA256, FileSHA256: img.FileSHA256, FileLength: proto.Uint64(img.FileLength),
		Mimetype: proto.String("image/webp"), Width: proto.Uint32(512), Height: proto.Uint32(512),
		IsAnimated: proto.Bool(true), MediaKeyTimestamp: proto.Int64(time.Now().Unix()),
		Emojis: proto.String("🔊"),
		Audio: &waE2E.StickerMessage_AudioMessage{AudioMessage: &waE2E.AudioMessage{
			URL: proto.String(aud.URL), DirectPath: proto.String(aud.DirectPath), MediaKey: aud.MediaKey,
			FileEncSHA256: aud.FileEncSHA256, FileSHA256: aud.FileSHA256, FileLength: proto.Uint64(aud.FileLength),
			Mimetype: proto.String("audio/ogg; codecs=opus"), Seconds: proto.Uint32(secs),
			MediaKeyTimestamp: proto.Int64(time.Now().Unix()),
		}},
	}}
	_, err = cli.SendMessage(ctx, group, msg)
	return err
}

// clientIP trusts X-Forwarded-For only when TRUST_PROXY=1 (behind Railway/Fly/nginx).
func clientIP(r *http.Request) string {
	if os.Getenv("TRUST_PROXY") == "1" {
		if x := r.Header.Get("X-Forwarded-For"); x != "" {
			return strings.TrimSpace(strings.Split(x, ",")[0])
		}
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}

func fail(w http.ResponseWriter, code int, m string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": m})
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
