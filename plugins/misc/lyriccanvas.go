package misc

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var neonRGB = []color.RGBA{
	{0, 255, 204, 255}, {0, 204, 255, 255}, {255, 119, 0, 255},
	{255, 255, 0, 255}, {255, 119, 170, 255}, {170, 102, 255, 255},
	{102, 255, 102, 255}, {255, 255, 255, 255},
}

var codeWrappers = [][2]string{
	{"const ", " = "},
	{"if (", ") await"},
	{"await ", "();"},
	{"let cause = ", " ??"},
	{"return ", ";"},
	{"pick.up(", ");"},
	{"println('", "')"},
	{"try('", "')"},
}

func codeify(text string, seed int) string {
	text = strings.ToLower(strings.ReplaceAll(text, "'", ""))
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = strings.Trim(w, ".,!?\"")
	}
	wrap := codeWrappers[seed%len(codeWrappers)]
	return wrap[0] + strings.Join(words, ".") + wrap[1]
}

func loadFace(size float64) (font.Face, error) {
	f, err := opentype.Parse(gomonobold.TTF)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

func drawCodeLine(img *image.RGBA, face font.Face, x, y int, text string, seed int, alpha uint8) {
	d := &font.Drawer{Dst: img, Face: face, Dot: fixed.P(x, y)}
	words := strings.Split(text, ".")
	for i, word := range words {
		c := neonRGB[(seed+i)%len(neonRGB)]
		c.R = uint8(int(c.R) * int(alpha) / 255)
		c.G = uint8(int(c.G) * int(alpha) / 255)
		c.B = uint8(int(c.B) * int(alpha) / 255)
		c.A = 255
		d.Src = image.NewUniform(c)
		d.DrawString(word)
		if i < len(words)-1 {
			d.Src = image.NewUniform(color.RGBA{120, 120, 120, 255})
			d.DrawString(".")
		}
	}
}

func renderLyricVideo(title string, lines []lyricLine, query string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "auric-lyricvideo-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	face, err := loadFace(46)
	if err != nil {
		return nil, err
	}
	smallFace, err := loadFace(30)
	if err != nil {
		return nil, err
	}
	end := lines[len(lines)-1].at + 4*time.Second
	fps := 8
	totalFrames := int(end.Seconds()) * fps
	if totalFrames > 360 {
		totalFrames = 360
	}
	for frame := 0; frame < totalFrames; frame++ {
		now := lines[0].at + time.Duration(frame)*time.Second/time.Duration(fps)
		img := image.NewRGBA(image.Rect(0, 0, 720, 1280))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{5, 5, 8, 255}), image.Point{}, draw.Src)
		current := 0
		for i, line := range lines {
			if now >= line.at {
				current = i
			}
		}
		line := lines[current]
		lineEnd := end
		if current+1 < len(lines) {
			lineEnd = lines[current+1].at
		}
		bar := image.Rect(0, 596, 720, 676)
		draw.Draw(img, bar, image.NewUniform(color.RGBA{28, 32, 40, 255}), image.Point{}, draw.Src)
		for back := 3; back >= 1; back-- {
			if current-back < 0 {
				continue
			}
			drawCodeLine(img, smallFace, 70, 640-back*80, codeify(lines[current-back].text, current-back), current-back, 110)
		}
		full := codeify(line.text, current)
		progress := float64(now-line.at) / float64(lineEnd-line.at)
		chars := int(progress * float64(len(full)))
		if chars > len(full) {
			chars = len(full)
		}
		if chars < 0 {
			chars = 0
		}
		partial := full[:chars]
		if frame%10 < 6 {
			partial += "|"
		}
		pan := int(progress * 160)
		drawCodeLine(img, face, 70-pan, 652, partial, current, 255)
		if current+1 < len(lines) {
			drawCodeLine(img, smallFace, 70, 740, codeify(lines[current+1].text, current+1), current+1, 70)
		}
		header := image.Rect(0, 300, 720, 380)
		draw.Draw(img, header, image.NewUniform(color.RGBA{16, 20, 28, 255}), image.Point{}, draw.Src)
		drawCodeLine(img, smallFace, 30, 345, title+".ts", 1, 200)
		terminal := image.Rect(0, 900, 720, 1010)
		draw.Draw(img, terminal, image.NewUniform(color.RGBA{12, 16, 22, 255}), image.Point{}, draw.Src)
		drawCodeLine(img, smallFace, 30, 945, "TERMINAL", 6, 255)
		drawCodeLine(img, smallFace, 30, 985, "warn  ln 04: ts(6133) never fades", 2, 180)
		for n := 0; n < 8; n++ {
			drawCodeLine(img, smallFace, 8, 470+n*80, fmt.Sprintf("%02d", n+1), 6, 160)
			gutter := image.Rect(52, 440+n*80, 55, 480+n*80)
			draw.Draw(img, gutter, image.NewUniform(color.RGBA{0, 200, 90, 255}), image.Point{}, draw.Src)
		}
		file, err := os.Create(filepath.Join(tmp, fmt.Sprintf("frame%04d.jpg", frame)))
		if err != nil {
			return nil, err
		}
		jpeg.Encode(file, img, &jpeg.Options{Quality: 80})
		file.Close()
	}
	outFile := filepath.Join(tmp, "video.mp4")
	duration := strconv.Itoa(int(end.Seconds()) + 1)
	audioFile := filepath.Join(tmp, "audio.m4a")
	audioCmd := exec.Command("yt-dlp", "-f", "bestaudio[ext=m4a]/bestaudio", "-o", audioFile, "ytsearch1:"+query)
	args := []string{"-y", "-framerate", strconv.Itoa(fps), "-i", filepath.Join(tmp, "frame%04d.jpg")}
	if audioCmd.Run() == nil {
		args = append(args, "-i", audioFile, "-map", "0:v", "-map", "1:a", "-c:a", "aac", "-shortest")
	}
	args = append(args, "-vf", "rotate=-0.07:ow=720:oh=1280:c=black,fps=30", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-t", duration, outFile)
	cmd := exec.Command("ffmpeg", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		parts := strings.Split(strings.TrimSpace(string(out)), "\n")
		return nil, fmt.Errorf("ffmpeg: %s", parts[len(parts)-1])
	}
	return os.ReadFile(outFile)
}
