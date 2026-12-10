package plugins

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"sort"
	"strconv"
	"strings"
)

func buildPDF(images [][]byte) ([]byte, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("no images")
	}
	jpegs := make([][]byte, len(images))
	sizes := make([][2]int, len(images))
	for i, data := range images {
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("image %d: %w", i+1, err)
		}
		var jb bytes.Buffer
		if err := jpeg.Encode(&jb, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, fmt.Errorf("image %d: %w", i+1, err)
		}
		jpegs[i] = jb.Bytes()
		b := img.Bounds()
		sizes[i] = [2]int{b.Dx(), b.Dy()}
	}

	const pageW, pageH = 595.0, 842.0
	n := len(images)
	catalogObj := 1
	pagesObj := 2
	pageObj := func(i int) int { return 3 + i }
	imgObj := func(i int) int { return 3 + n + i }
	contentObj := func(i int) int { return 3 + 2*n + i }
	totalObjs := 3 + 3*n

	var buf bytes.Buffer
	offsets := make([]int, totalObjs+1)
	buf.WriteString("%PDF-1.4\n")
	beginObj := func(num int) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", num)
	}
	endObj := func() { buf.WriteString("endobj\n") }

	kids := make([]string, n)
	for i := range kids {
		kids[i] = strconv.Itoa(pageObj(i)) + " 0 R"
	}
	beginObj(catalogObj)
	fmt.Fprintf(&buf, "<< /Type /Catalog /Pages %d 0 R >>\n", pagesObj)
	endObj()
	beginObj(pagesObj)
	fmt.Fprintf(&buf, "<< /Type /Pages /Kids [%s] /Count %d >>\n", strings.Join(kids, " "), n)
	endObj()
	for i := 0; i < n; i++ {
		beginObj(pageObj(i))
		fmt.Fprintf(&buf, "<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /XObject << /Im%d %d 0 R >> >> /Contents %d 0 R >>\n", pagesObj, pageW, pageH, i, imgObj(i), contentObj(i))
		endObj()
	}
	for i := 0; i < n; i++ {
		beginObj(imgObj(i))
		fmt.Fprintf(&buf, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", sizes[i][0], sizes[i][1], len(jpegs[i]))
		buf.Write(jpegs[i])
		buf.WriteString("\nendstream\n")
		endObj()
	}
	for i := 0; i < n; i++ {
		iw, ih := float64(sizes[i][0]), float64(sizes[i][1])
		scale := pageW / iw
		if pageH/ih < scale {
			scale = pageH / ih
		}
		dw, dh := iw*scale, ih*scale
		x, y := (pageW-dw)/2, (pageH-dh)/2
		stream := fmt.Sprintf("q %.2f 0 0 %.2f %.2f %.2f cm /Im%d Do Q\n", dw, dh, x, y, i)
		beginObj(contentObj(i))
		fmt.Fprintf(&buf, "<< /Length %d >>\nstream\n%s\nendstream\n", len(stream), stream)
		endObj()
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= totalObjs; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, catalogObj, xrefPos)
	return buf.Bytes(), nil
}

func pdfFromImages(paths []string) ([]byte, error) {
	sorted := append([]string(nil), paths...)
	sort.Slice(sorted, func(i, j int) bool {
		return pageNumLess(sorted[i], sorted[j])
	})
	images := make([][]byte, 0, len(sorted))
	for _, p := range sorted {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		images = append(images, data)
	}
	return buildPDF(images)
}

func pageNumLess(a, b string) bool {
	na := leadingInt(fileBase(a))
	nb := leadingInt(fileBase(b))
	if na != nb {
		return na < nb
	}
	return a < b
}

func fileBase(p string) string {
	if idx := strings.LastIndex(p, "/"); idx >= 0 {
		return p[idx+1:]
	}
	return p
}

func leadingInt(name string) int {
	digits := ""
	for _, r := range name {
		if r < '0' || r > '9' {
			break
		}
		digits += string(r)
	}
	if digits == "" {
		return -1
	}
	v, _ := strconv.Atoi(digits)
	return v
}
