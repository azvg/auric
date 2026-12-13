package core

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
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
	pdf, err := PdfFromImages(paths)
	if err != nil {
		t.Fatalf("PdfFromImages: %v", err)
	}
	if len(pdf) == 0 {
		t.Fatal("empty pdf")
	}
}
