package misc

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	l2VidW   = 720
	l2VidH   = 1280
	l2VidFPS = 40
)

var (
	l2ColBG     = [3]uint8{5, 8, 11}
	l2ColWindow = [3]uint8{13, 18, 24}
	l2ColTitle  = [3]uint8{24, 32, 42}
	l2ColBorder = [3]uint8{43, 56, 72}
	l2ColGreen  = [3]uint8{74, 222, 128}
	l2ColWhite  = [3]uint8{235, 242, 248}
	l2ColDim    = [3]uint8{120, 138, 152}
	l2ColFaint  = [3]uint8{82, 98, 112}
	l2ColCyan   = [3]uint8{103, 232, 249}
	l2ColRed    = [3]uint8{255, 95, 86}
	l2ColYellow = [3]uint8{255, 189, 46}
	l2ColDotGrn = [3]uint8{39, 201, 63}
	l2ColBarBG  = [3]uint8{30, 41, 54}
)

func l2ClampF(v, a, b float64) float64 {
	return math.Max(a, math.Min(b, v))
}

func l2SmoothF(t float64) float64 {
	t = l2ClampF(t, 0, 1)
	return t * t * (3 - 2*t)
}

func l2LoadFace(ttf []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

const (
	l2RowPrompt = iota
	l2RowOutput
	l2RowLyric
	l2RowBlank
)

type l2TermRow struct {
	prefix  string
	text    string
	kind    int
	group   int
	at      float64
	typeDur float64
}

type l2Scene struct {
	title  string
	rows   []l2TermRow
	dur    float64
	mono   font.Face
	monoIt font.Face
	small  font.Face
	charW  float64
}

func l2Slug(title string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 16 {
		s = strings.Trim(s[:16], "-")
	}
	if s == "" {
		s = "song"
	}
	return s
}

func l2Wrap(text string, maxChars int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		for len([]rune(word)) > maxChars {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			r := []rune(word)
			lines = append(lines, string(r[:maxChars]))
			word = string(r[maxChars:])
		}
		if line == "" {
			line = word
		} else if len([]rune(line))+1+len([]rune(word)) <= maxChars {
			line += " " + word
		} else {
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

func l2NewScene(title string, src []lyricLine, start, dur float64) (*l2Scene, error) {
	mono, err := l2LoadFace(gomono.TTF, 26)
	if err != nil {
		return nil, err
	}
	monoIt, err := l2LoadFace(gomonoitalic.TTF, 26)
	if err != nil {
		return nil, err
	}
	small, err := l2LoadFace(goregular.TTF, 21)
	if err != nil {
		return nil, err
	}
	sc := &l2Scene{title: title, dur: dur, mono: mono, monoIt: monoIt, small: small}
	sc.charW = float64(font.MeasureString(mono, "M").Ceil())
	maxChars := int((l2VidW - 72 - 56) / sc.charW)
	if maxChars < 16 {
		maxChars = 16
	}
	prompt := "ayaz@linux:~$ "
	sc.rows = append(sc.rows, l2TermRow{prefix: prompt, text: "./play " + l2Slug(title), kind: l2RowPrompt, group: -1, at: 0.25, typeDur: 0.9})
	sc.rows = append(sc.rows, l2TermRow{text: "loading lyrics ... ok", kind: l2RowOutput, group: -1, at: 1.35, typeDur: 0.01})
	sc.rows = append(sc.rows, l2TermRow{kind: l2RowBlank, group: -1, at: 1.5, typeDur: 0.01})
	for i, line := range src {
		at := line.at.Seconds() - start
		gap := 3.0
		if i+1 < len(src) {
			gap = src[i+1].at.Seconds() - line.at.Seconds()
		}
		typeDur := l2ClampF(gap*0.75, 0.4, 2.5)
		wrapped := l2Wrap(line.text, maxChars-2)
		for j, part := range wrapped {
			prefix := "  "
			if j == 0 {
				prefix = "> "
			}
			sc.rows = append(sc.rows, l2TermRow{prefix: prefix, text: part, kind: l2RowLyric, group: i, at: at, typeDur: typeDur})
		}
	}
	endAt := src[len(src)-1].at.Seconds() - start + 1.6
	sc.rows = append(sc.rows, l2TermRow{kind: l2RowBlank, group: -1, at: endAt, typeDur: 0.01})
	sc.rows = append(sc.rows, l2TermRow{prefix: prompt, kind: l2RowPrompt, group: -1, at: endAt, typeDur: 0.01})
	return sc, nil
}

func (s *l2Scene) clone() (*l2Scene, error) {
	mono, err := l2LoadFace(gomono.TTF, 26)
	if err != nil {
		return nil, err
	}
	monoIt, err := l2LoadFace(gomonoitalic.TTF, 26)
	if err != nil {
		return nil, err
	}
	small, err := l2LoadFace(goregular.TTF, 21)
	if err != nil {
		return nil, err
	}
	c := *s
	c.mono, c.monoIt, c.small = mono, monoIt, small
	return &c, nil
}

func l2Blend(img *image.RGBA, x, y int, col [3]uint8, alpha float64) {
	if x < 0 || y < 0 || x >= l2VidW || y >= l2VidH || alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	i := img.PixOffset(x, y)
	for c := 0; c < 3; c++ {
		img.Pix[i+c] = uint8(float64(img.Pix[i+c])*(1-alpha) + float64(col[c])*alpha)
	}
	img.Pix[i+3] = 255
}

func l2FillRect(img *image.RGBA, x0, y0, x1, y1 float64, col [3]uint8, alpha float64) {
	for y := int(math.Floor(y0)); y < int(math.Ceil(y1)); y++ {
		for x := int(math.Floor(x0)); x < int(math.Ceil(x1)); x++ {
			l2Blend(img, x, y, col, alpha)
		}
	}
}

func l2RoundRect(img *image.RGBA, x0, y0, x1, y1, r float64, col [3]uint8, alpha float64) {
	for y := int(math.Floor(y0)); y < int(math.Ceil(y1)); y++ {
		for x := int(math.Floor(x0)); x < int(math.Ceil(x1)); x++ {
			cx := l2ClampF(float64(x), x0+r, x1-r)
			cy := l2ClampF(float64(y), y0+r, y1-r)
			if math.Hypot(float64(x)-cx, float64(y)-cy) <= r {
				l2Blend(img, x, y, col, alpha)
			}
		}
	}
}

func l2Circle(img *image.RGBA, cx, cy, r float64, col [3]uint8, alpha float64) {
	for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
		for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
			if math.Hypot(float64(x)-cx, float64(y)-cy) <= r {
				l2Blend(img, x, y, col, alpha)
			}
		}
	}
}

func (s *l2Scene) drawText(img *image.RGBA, str string, x, yBase float64, col [3]uint8, alpha float64, face font.Face) float64 {
	if str == "" || alpha <= 0 {
		return 0
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], uint8(l2ClampF(alpha, 0, 1) * 255)}),
		Face: face,
		Dot:  fixed.P(int(math.Round(x)), int(math.Round(yBase))),
	}
	d.DrawString(str)
	return float64(font.MeasureString(face, str).Ceil())
}

func (s *l2Scene) revealed(row l2TermRow, t float64) (string, bool) {
	if t < row.at {
		return "", false
	}
	runes := []rune(row.text)
	if row.typeDur <= 0 {
		return row.text, true
	}
	n := int(l2ClampF((t-row.at)/row.typeDur, 0, 1) * float64(len(runes)))
	return string(runes[:n]), true
}

func (s *l2Scene) scrollOffset(t float64, visible int) float64 {
	target := 0.0
	prev := 0.0
	changeAt := 0.0
	shown := 0
	for _, row := range s.rows {
		if t >= row.at {
			shown++
		}
	}
	if shown > visible {
		target = float64(shown - visible)
	}
	for _, row := range s.rows {
		if row.at > t {
			break
		}
		count := 0
		for _, r := range s.rows {
			if r.at <= row.at {
				count++
			}
		}
		if count > visible {
			prev = target
			target = float64(count - visible)
			changeAt = row.at
		}
	}
	if target == prev {
		return target
	}
	return prev + (target-prev)*l2SmoothF((t-changeAt)/0.35)
}

func (s *l2Scene) renderFrame(t float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, l2VidW, l2VidH))
	for y := 0; y < l2VidH; y++ {
		f := float64(y) / l2VidH
		col := [3]uint8{uint8(8 + 4*(1-f)), uint8(12 + 5*(1-f)), uint8(17 + 7*(1-f))}
		for x := 0; x < l2VidW; x++ {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col[0], col[1], col[2], 255
		}
	}
	fadeIn := l2SmoothF(t / 0.5)
	fadeOut := 1.0
	if s.dur-t < 0.5 {
		fadeOut = l2ClampF((s.dur-t)/0.5, 0, 1)
	}
	alpha := fadeIn * fadeOut
	slideY := (1 - fadeIn) * 28
	winX, winY := 36.0, 84.0+slideY
	winW, winH := float64(l2VidW-72), 1108.0
	l2RoundRect(img, winX+4, winY+10, winX+winW+4, winY+winH+10, 18, [3]uint8{0, 0, 0}, 0.45*alpha)
	l2RoundRect(img, winX, winY, winX+winW, winY+winH, 18, l2ColWindow, alpha)
	l2RoundRect(img, winX, winY, winX+winW, winY+64, 18, l2ColTitle, alpha)
	l2FillRect(img, winX, winY+46, winX+winW, winY+64, l2ColTitle, alpha)
	l2FillRect(img, winX, winY+64, winX+winW, winY+65, l2ColBorder, alpha)
	for i, col := range [][3]uint8{l2ColRed, l2ColYellow, l2ColDotGrn} {
		l2Circle(img, winX+34+float64(i)*34, winY+32, 10, col, alpha)
	}
	winTitle := "ayaz@linux: ~/music"
	tw := float64(font.MeasureString(s.small, winTitle).Ceil())
	s.drawText(img, winTitle, winX+(winW-tw)/2, winY+40, l2ColDim, alpha, s.small)
	padX := winX + 28
	topY := winY + 64 + 52
	lineH := 46.0
	visible := int((winH - 64 - 52 - 64) / lineH)
	offset := s.scrollOffset(t, visible)
	activeGroup := -1
	for _, row := range s.rows {
		if row.kind == l2RowLyric && t >= row.at {
			activeGroup = row.group
		}
	}
	cursorX, cursorY := padX, topY
	cursorShown := false
	for i, row := range s.rows {
		y := topY + (float64(i)-offset)*lineH
		if y < winY+64+20 || y > winY+winH-64 {
			continue
		}
		text, shown := s.revealed(row, t)
		if !shown {
			continue
		}
		x := padX
		switch row.kind {
		case l2RowPrompt:
			x += s.drawText(img, row.prefix, x, y, l2ColGreen, alpha, s.mono)
			x += s.drawText(img, text, x, y, l2ColWhite, alpha, s.mono)
		case l2RowOutput:
			x += s.drawText(img, text, x, y, l2ColFaint, alpha, s.monoIt)
		case l2RowLyric:
			if row.group == activeGroup {
				x += s.drawText(img, row.prefix, x, y, l2ColGreen, alpha, s.mono)
				x += s.drawText(img, text, x, y, l2ColWhite, alpha, s.mono)
			} else {
				x += s.drawText(img, row.prefix, x, y, l2ColFaint, alpha, s.mono)
				x += s.drawText(img, text, x, y, l2ColDim, alpha, s.mono)
			}
		}
		cursorX, cursorY, cursorShown = x+4, y, true
	}
	if cursorShown && math.Mod(t, 1.06) < 0.62 {
		l2FillRect(img, cursorX, cursorY-27, cursorX+16, cursorY+7, l2ColGreen, 0.9*alpha)
	}
	barY := winY + winH - 44
	prog := l2ClampF(t/s.dur, 0, 1)
	barW := winW - 56
	l2RoundRect(img, padX, barY, padX+barW, barY+6, 3, l2ColBarBG, alpha)
	l2RoundRect(img, padX, barY, padX+barW*prog, barY+6, 3, l2ColGreen, alpha)
	status := fmt.Sprintf("%d:%02d / %d:%02d", int(t)/60, int(t)%60, int(s.dur)/60, int(s.dur)%60)
	sw := float64(font.MeasureString(s.small, status).Ceil())
	s.drawText(img, status, winX+winW-28-sw, barY-12, l2ColFaint, alpha, s.small)
	return img
}

type l2LyricAudioCandidate struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Uploader string  `json:"uploader"`
	Duration float64 `json:"duration"`
	URL      string  `json:"webpage_url"`
	FlatURL  string  `json:"url"`
}

func l2PickLyricAudio(candidates []l2LyricAudioCandidate, duration float64) string {
	return l2PickLyricAudioCandidate(candidates, duration).ID
}

func l2PickLyricAudioCandidate(candidates []l2LyricAudioCandidate, duration float64) l2LyricAudioCandidate {
	var best l2LyricAudioCandidate
	bestScore := math.Inf(1)
	for _, c := range candidates {
		if c.ID == "" {
			continue
		}
		score := 0.0
		if duration > 0 && c.Duration > 0 {
			score = math.Abs(c.Duration - duration)
		}
		text := strings.ToLower(c.Title + " " + c.Channel + " " + c.Uploader)
		for _, word := range []string{"live", "remix", "cover", "sped up", "slowed", "reverb", "karaoke", "instrumental", "reaction", "nightcore", "8d audio"} {
			if strings.Contains(text, word) {
				score += 30
			}
		}
		if strings.Contains(text, "official audio") || strings.Contains(text, "- topic") {
			score -= 5
		}
		if score < bestScore {
			bestScore = score
			best = c
		}
	}
	return best
}

func l2SearchLyricAudio(search string) []l2LyricAudioCandidate {
	out, err := exec.Command("yt-dlp", "--dump-json", "--no-playlist", "--flat-playlist", search).Output()
	if err != nil {
		return nil
	}
	var candidates []l2LyricAudioCandidate
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var c l2LyricAudioCandidate
		if json.Unmarshal([]byte(line), &c) == nil {
			candidates = append(candidates, c)
		}
	}
	return candidates
}

func l2TryLyricAudio(target, audioFile string) bool {
	_ = os.Remove(audioFile)
	if exec.Command("yt-dlp", "-f", "bestaudio[ext=m4a]/bestaudio", "--no-playlist", "-o", audioFile, target).Run() != nil {
		return false
	}
	info, err := os.Stat(audioFile)
	return err == nil && info.Size() > 0
}

func l2DownloadLyricAudio(query string, duration float64, audioFile string) bool {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return false
	}
	target := "ytsearch1:" + query
	if duration > 0 {
		if id := l2PickLyricAudio(l2SearchLyricAudio("ytsearch5:"+query), duration); id != "" {
			target = "https://www.youtube.com/watch?v=" + id
		}
	}
	if l2TryLyricAudio(target, audioFile) {
		return true
	}
	if c := l2PickLyricAudioCandidate(l2SearchLyricAudio("scsearch10:"+query), duration); c.URL != "" || strings.HasPrefix(c.FlatURL, "http") {
		if c.URL == "" {
			c.URL = c.FlatURL
		}
		return l2TryLyricAudio(c.URL, audioFile)
	}
	return l2TryLyricAudio("scsearch1:"+query, audioFile)
}

func l2RenderLyricVideo(title string, lines []lyricLine, query string, duration float64) ([]byte, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("no lyrics")
	}
	tmp, err := os.MkdirTemp("", "auric-lyricvideo-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	start := math.Max(0, lines[0].at.Seconds()-2.2)
	end := lines[len(lines)-1].at.Seconds() + 4
	if end-start > 45 {
		end = start + 45
	}
	dur := end - start
	sc, err := l2NewScene(title, lines, start, dur)
	if err != nil {
		return nil, err
	}
	audioFile := filepath.Join(tmp, "audio.m4a")
	hasAudio := l2DownloadLyricAudio(query, duration, audioFile)
	outFile := filepath.Join(tmp, "video.mp4")
	args := []string{"-y", "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", l2VidW, l2VidH), "-r", strconv.Itoa(l2VidFPS), "-i", "pipe:0"}
	if hasAudio {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 2, 64),
			"-t", strconv.FormatFloat(dur, 'f', 2, 64), "-i", audioFile,
			"-map", "0:v:0", "-map", "1:a:0")
	}
	args = append(args, "-vf", "scale=1080:1920:flags=lanczos,format=yuv420p", "-c:v", "libx264",
		"-preset", "ultrafast", "-crf", "18", "-profile:v", "high", "-g", "40")
	if hasAudio {
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "44100", "-ac", "2",
			"-af", fmt.Sprintf("afade=t=in:st=0:d=0.25,afade=t=out:st=%.2f:d=0.6,apad", math.Max(0, dur-0.6)),
			"-shortest")
	}
	args = append(args, "-movflags", "+faststart", outFile)
	cmd := exec.Command("ffmpeg", args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	frames := int(math.Round(dur * l2VidFPS))
	workers := runtime.NumCPU()
	if workers > 4 {
		workers = 4
	}
	workerScenes := make([]*l2Scene, workers)
	for w := 0; w < workers; w++ {
		clone, err := sc.clone()
		if err != nil {
			return nil, err
		}
		workerScenes[w] = clone
	}
	rendered := make([]*image.RGBA, workers)
writeLoop:
	for base := 0; base < frames; base += workers {
		var wg sync.WaitGroup
		for w := 0; w < workers && base+w < frames; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				rendered[w] = workerScenes[w].renderFrame(float64(base+w) / l2VidFPS)
			}(w)
		}
		wg.Wait()
		for w := 0; w < workers && base+w < frames; w++ {
			if _, err := stdin.Write(rendered[w].Pix); err != nil {
				break writeLoop
			}
		}
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		parts := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("ffmpeg: %s", parts[len(parts)-1])
	}
	return os.ReadFile(outFile)
}
