package plugins

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	goqrcode "github.com/skip2/go-qrcode"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildPDF(t *testing.T) {
	pages := [][]byte{makeTestPNG(t, 100, 80), makeTestPNG(t, 60, 120)}
	pdf, err := buildPDF(pages)
	if err != nil {
		t.Fatalf("buildPDF: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatal("pdf missing header")
	}
	if !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatal("pdf missing EOF marker")
	}
	if count := bytes.Count(pdf, []byte("/Type /Page ")); count != 2 {
		t.Fatalf("expected 2 page objects, got %d", count)
	}
	if count := bytes.Count(pdf, []byte("/Subtype /Image")); count != 2 {
		t.Fatalf("expected 2 image objects, got %d", count)
	}
	if _, err := buildPDF(nil); err == nil {
		t.Fatal("buildPDF(nil) should fail")
	}
	if _, err := buildPDF([][]byte{[]byte("not an image")}); err == nil {
		t.Fatal("buildPDF with bad image should fail")
	}
}

func TestPdfFromImagesSortsNumerically(t *testing.T) {
	tmp := t.TempDir()
	for _, name := range []string{"10.png", "2.png", "1.png"} {
		if err := os.WriteFile(filepath.Join(tmp, name), makeTestPNG(t, 10, 10), 0600); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{
		filepath.Join(tmp, "10.png"),
		filepath.Join(tmp, "2.png"),
		filepath.Join(tmp, "1.png"),
	}
	pdf, err := pdfFromImages(paths)
	if err != nil {
		t.Fatalf("pdfFromImages: %v", err)
	}
	if len(pdf) == 0 {
		t.Fatal("empty pdf")
	}
}

func TestQREncodeDecode(t *testing.T) {
	text := "https://example.com/hello?x=1"
	pngBytes, err := goqrcode.Encode(text, goqrcode.Medium, 512)
	if err != nil {
		t.Fatalf("qr encode: %v", err)
	}
	got, err := decodeQR(pngBytes)
	if err != nil {
		t.Fatalf("qr decode: %v", err)
	}
	if got != text {
		t.Fatalf("qr round trip = %q, want %q", got, text)
	}
	if _, err := decodeQR(makeTestPNG(t, 40, 40)); err == nil {
		t.Fatal("decoding a non-QR image should fail")
	}
}

func TestParseTakeArgs(t *testing.T) {
	t.Setenv("STICKER_PACKNAME", "")
	pack, author := parseTakeArgs("My Pack,John")
	if pack != "My Pack" || author != "John" {
		t.Fatalf("parseTakeArgs = %q, %q", pack, author)
	}
	pack, author = parseTakeArgs("")
	if pack != "Auric" || author != "Auric" {
		t.Fatalf("parseTakeArgs empty = %q, %q", pack, author)
	}
	pack, author = parseTakeArgs("Only Pack")
	if pack != "Only Pack" || author != "Auric" {
		t.Fatalf("parseTakeArgs one part = %q, %q", pack, author)
	}
}

func TestStickerPackName(t *testing.T) {
	t.Setenv("STICKER_PACKNAME", "")
	if pack, author := stickerPackName(); pack != "Auric" || author != "Auric" {
		t.Fatalf("unset = %q, %q", pack, author)
	}
	t.Setenv("STICKER_PACKNAME", "My Pack,Me")
	if pack, author := stickerPackName(); pack != "My Pack" || author != "Me" {
		t.Fatalf("set = %q, %q", pack, author)
	}
	t.Setenv("STICKER_PACKNAME", "Only Pack")
	if pack, author := stickerPackName(); pack != "Only Pack" || author != "Auric" {
		t.Fatalf("one part = %q, %q", pack, author)
	}
	t.Setenv("STICKER_PACKNAME", "false")
	if pack, author := stickerPackName(); pack != "" || author != "" {
		t.Fatalf("false = %q, %q", pack, author)
	}
	t.Setenv("STICKER_PACKNAME", "Var Pack,Var Author")
	if pack, author := parseTakeArgs(""); pack != "Var Pack" || author != "Var Author" {
		t.Fatalf("take default from var = %q, %q", pack, author)
	}
	if pack, author := parseTakeArgs("Arg Pack"); pack != "Arg Pack" || author != "Var Author" {
		t.Fatalf("take arg overrides pack only = %q, %q", pack, author)
	}
}

func TestInjectWebPExif(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	pngPath := filepath.Join(tmp, "in.png")
	if err := os.WriteFile(pngPath, makeTestPNG(t, 64, 64), 0600); err != nil {
		t.Fatal(err)
	}
	webpPath := filepath.Join(tmp, "in.webp")
	cmd := exec.Command("ffmpeg", "-y", "-i", pngPath, "-c:v", "libwebp", webpPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg png->webp: %v\n%s", err, out)
	}
	orig, err := os.ReadFile(webpPath)
	if err != nil {
		t.Fatal(err)
	}
	stamped, err := injectWebPExif(orig, "Test Pack", "Tester")
	if err != nil {
		t.Fatalf("injectWebPExif: %v", err)
	}
	if string(stamped[0:4]) != "RIFF" || string(stamped[8:12]) != "WEBP" {
		t.Fatal("stamped file is not webp")
	}
	if int(binary.LittleEndian.Uint32(stamped[4:8])) != len(stamped)-8 {
		t.Fatal("RIFF size field is wrong")
	}
	tags := webpChunkTags(stamped)
	if len(tags) < 3 || tags[0] != "VP8X" {
		t.Fatalf("first chunk must be VP8X, got %v", tags)
	}
	if stamped[20]&0x08 == 0 {
		t.Fatal("VP8X EXIF flag is not set")
	}
	canvasW := int(stamped[24]) | int(stamped[25])<<8 | int(stamped[26])<<16
	canvasH := int(stamped[27]) | int(stamped[28])<<8 | int(stamped[29])<<16
	if canvasW+1 != 64 || canvasH+1 != 64 {
		t.Fatalf("VP8X canvas = %dx%d, want 64x64", canvasW+1, canvasH+1)
	}
	exifIdx, imgIdx := -1, -1
	for i, tag := range tags {
		if tag == "EXIF" {
			exifIdx = i
		}
		if tag == "VP8 " || tag == "VP8L" {
			imgIdx = i
		}
	}
	if exifIdx < 0 || imgIdx < 0 || exifIdx < imgIdx {
		t.Fatalf("EXIF must come after the image chunk, got %v", tags)
	}
	exifJSON := extractWebPExif(t, stamped)
	var meta map[string]any
	if err := json.Unmarshal(exifJSON, &meta); err != nil {
		t.Fatalf("exif json: %v", err)
	}
	if meta["sticker-pack-name"] != "Test Pack" || meta["sticker-pack-publisher"] != "Tester" {
		t.Fatalf("exif metadata = %v", meta)
	}
	stamped2, err := injectWebPExif(stamped, "Pack2", "Author2")
	if err != nil {
		t.Fatalf("re-inject: %v", err)
	}
	exifJSON2 := extractWebPExif(t, stamped2)
	var meta2 map[string]any
	if err := json.Unmarshal(exifJSON2, &meta2); err != nil {
		t.Fatalf("exif json 2: %v", err)
	}
	if meta2["sticker-pack-name"] != "Pack2" {
		t.Fatalf("re-inject did not replace exif: %v", meta2)
	}
	if _, err := injectWebPExif([]byte("not webp"), "P", "A"); err == nil {
		t.Fatal("injectWebPExif on non-webp should fail")
	}
}

func webpChunkTags(webp []byte) []string {
	var tags []string
	off := 12
	for off+8 <= len(webp) {
		tag := string(webp[off : off+4])
		size := int(binary.LittleEndian.Uint32(webp[off+4 : off+8]))
		tags = append(tags, tag)
		end := off + 8 + size
		if size%2 == 1 {
			end++
		}
		if end > len(webp) {
			break
		}
		off = end
	}
	return tags
}

func extractWebPExif(t *testing.T, webp []byte) []byte {
	t.Helper()
	off := 12
	for off+8 <= len(webp) {
		tag := string(webp[off : off+4])
		size := int(binary.LittleEndian.Uint32(webp[off+4 : off+8]))
		if tag == "EXIF" {
			chunk := webp[off+8 : off+8+size]
			if len(chunk) > 22 {
				return chunk[22:]
			}
			return chunk
		}
		end := off + 8 + size
		if size%2 == 1 {
			end++
		}
		off = end
	}
	t.Fatal("no EXIF chunk found")
	return nil
}

func TestCircleStickerFilter(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	in := filepath.Join(tmp, "in.png")
	if err := os.WriteFile(in, makeTestPNG(t, 200, 120), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(tmp, "circle.webp")
	filter := "scale=512:512:force_original_aspect_ratio=increase,crop=512:512,format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='if(lt(pow(X-256,2)+pow(Y-256,2),pow(254,2)),255,0)'"
	if err := ffmpegFilterFile(in, out, filter, "-c:v", "libwebp", "-lossless", "0", "-q:v", "90"); err != nil {
		t.Fatalf("circle filter: %v", err)
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() < 100 {
		t.Fatalf("circle output missing/small: %v %v", st, err)
	}
	data, _ := os.ReadFile(out)
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatal("circle output is not webp")
	}
}

func TestParseApkFixtures(t *testing.T) {
	searchHTML := `<html><body>
<div class="appRow"><div class="table-row"><div class="table-cell"><div>
<h5 class="appRowTitle wrapText marginZero block-on-mobile" title="WhatsApp Messenger 2.25.1"><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/">WhatsApp</a></h5>
</div></div></div></div>
<div class="appRow"><div class="table-row"><div class="table-cell"><div>
<h5 class="appRowTitle wrapText marginZero block-on-mobile" title="WhatsApp Business"><a href="/apk/whatsapp-inc/whatsapp-business/">Business</a></h5>
</div></div></div></div>
</body></html>`
	results := parseApkSearchResults(searchHTML)
	if len(results) != 2 {
		t.Fatalf("search results = %d, want 2", len(results))
	}
	if results[0].Title != "WhatsApp Messenger 2.25.1" || !strings.HasPrefix(results[0].URL, "https://www.apkmirror.com/apk/") {
		t.Fatalf("first result = %+v", results[0])
	}

	variantHTML := `<html><body>
<div class="tab-pane"><div><div><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/download/">arm64-v8a <span class="apkm-badge">APK</span></a></div></div></div>
<div class="tab-pane"><div><div><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/armeabi-v7a/download/">armeabi-v7a <span class="apkm-badge">APK</span></a></div></div></div>
</body></html>`
	variants := parseApkVariants(variantHTML)
	if len(variants) != 2 {
		t.Fatalf("variants = %d, want 2: %+v", len(variants), variants)
	}

	dlHTML := `<html><body><div class="center f-sm-50"><div><a id="download-link" href="https://www.apkmirror.com/wp-content/themes/APKMirror/download.php?id=12345">Download</a></div></div></body></html>`
	link := parseApkDownloadLink(dlHTML, "https://www.apkmirror.com/x-download/")
	if link != "https://www.apkmirror.com/wp-content/themes/APKMirror/download.php?id=12345" {
		t.Fatalf("download link = %q", link)
	}
	if got := resolveApkURL("/download/?key=abc", "https://www.apkmirror.com/x"); got != "https://www.apkmirror.com/download/?key=abc" {
		t.Fatalf("resolveApkURL = %q", got)
	}
}

func TestMarkForwarded(t *testing.T) {
	msg := markForwarded(&waProto.Message{Conversation: proto.String("hello")})
	ext := msg.GetExtendedTextMessage()
	if ext == nil || !ext.GetContextInfo().GetIsForwarded() || ext.GetContextInfo().GetForwardingScore() != 1 {
		t.Fatalf("markForwarded did not set forwarding flags: %+v", msg)
	}
	if ext.GetText() != "hello" {
		t.Fatalf("markForwarded changed text: %q", ext.GetText())
	}
}
