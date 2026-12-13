package misc

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	goqrcode "github.com/skip2/go-qrcode"
)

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
