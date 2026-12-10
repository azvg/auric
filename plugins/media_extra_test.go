package plugins

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCutArgs(t *testing.T) {
	start, dur, ok := parseCutArgs("0;10")
	if !ok || start != "0" || dur != "10" {
		t.Fatalf("parseCutArgs(0;10) = %q, %q, %v", start, dur, ok)
	}
	if _, _, ok := parseCutArgs("0"); ok {
		t.Fatal("parseCutArgs(0) should fail")
	}
	if _, _, ok := parseCutArgs("a;b"); ok {
		t.Fatal("parseCutArgs(a;b) should fail")
	}
	if _, _, ok := parseCutArgs("0;"); ok {
		t.Fatal("parseCutArgs(0;) should fail")
	}
}

func TestParseGain(t *testing.T) {
	g, ok := parseGain("", "10")
	if !ok || g != "10" {
		t.Fatalf("parseGain empty = %q, %v", g, ok)
	}
	g, ok = parseGain("15", "10")
	if !ok || g != "15" {
		t.Fatalf("parseGain 15 = %q, %v", g, ok)
	}
	if _, ok := parseGain("abc", "10"); ok {
		t.Fatal("parseGain abc should fail")
	}
	if _, ok := parseGain("100", "10"); ok {
		t.Fatal("parseGain 100 should fail")
	}
}

func TestRotateFilter(t *testing.T) {
	for mode, want := range map[string]string{
		"right": "transpose=1",
		"left":  "transpose=2",
		"flip":  "transpose=2,transpose=2",
	} {
		got, ok := rotateFilter(mode)
		if !ok || got != want {
			t.Fatalf("rotateFilter(%s) = %q, %v", mode, got, ok)
		}
	}
	if _, ok := rotateFilter("upside"); ok {
		t.Fatal("rotateFilter(upside) should fail")
	}
}

func TestPageNumLess(t *testing.T) {
	if !pageNumLess("2.jpg", "10.jpg") {
		t.Fatal("2.jpg should sort before 10.jpg")
	}
	if pageNumLess("10.jpg", "2.jpg") {
		t.Fatal("10.jpg should sort after 2.jpg")
	}
}

func TestParseApkArgs(t *testing.T) {
	q, idx, ok := parseApkArgs("whatsapp")
	if !ok || q != "whatsapp" || len(idx) != 0 {
		t.Fatalf("parseApkArgs whatsapp = %q, %v, %v", q, idx, ok)
	}
	q, idx, ok = parseApkArgs("whatsapp,2,1")
	if !ok || q != "whatsapp" || len(idx) != 2 || idx[0] != 2 || idx[1] != 1 {
		t.Fatalf("parseApkArgs whatsapp,2,1 = %q, %v, %v", q, idx, ok)
	}
	if _, _, ok := parseApkArgs("whatsapp,abc"); ok {
		t.Fatal("parseApkArgs with non-numeric index should fail")
	}
	if _, _, ok := parseApkArgs(""); ok {
		t.Fatal("parseApkArgs empty should fail")
	}
}

func TestParseForwardTargets(t *testing.T) {
	targets := parseForwardTargets("923001234567, 120363025555555555@g.us, 923001234568@s.whatsapp.net")
	if len(targets) != 3 {
		t.Fatalf("expected 3 targets, got %d: %v", len(targets), targets)
	}
	if targets[0].Server != "s.whatsapp.net" || targets[0].User != "923001234567" {
		t.Fatalf("phone target = %v", targets[0])
	}
	if targets[1].Server != "g.us" {
		t.Fatalf("group target = %v", targets[1])
	}
	if targets[2].User != "923001234568" {
		t.Fatalf("jid target = %v", targets[2])
	}
	if len(parseForwardTargets("not-a-number")) != 0 {
		t.Fatal("invalid target should be dropped")
	}
}

func TestParseSpotifyLink(t *testing.T) {
	kind, id, ok := parseSpotifyLink("https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC?si=x")
	if !ok || kind != "track" || id != "4uLU6hMCjMI75M1A2tKUQC" {
		t.Fatalf("track link = %q, %q, %v", kind, id, ok)
	}
	kind, id, ok = parseSpotifyLink("spotify:playlist:37i9dQZF1DXcBWIGoYBM5M")
	if !ok || kind != "playlist" || id != "37i9dQZF1DXcBWIGoYBM5M" {
		t.Fatalf("playlist uri = %q, %q, %v", kind, id, ok)
	}
	if _, _, ok := parseSpotifyLink("https://youtube.com/watch?v=x"); ok {
		t.Fatal("youtube link should not parse as spotify")
	}
}

func TestParseImgArgs(t *testing.T) {
	q, lim := parseImgArgs("cats 3")
	if q != "cats" || lim != 3 {
		t.Fatalf("parseImgArgs cats 3 = %q, %d", q, lim)
	}
	q, lim = parseImgArgs("sunset")
	if q != "sunset" || lim != 3 {
		t.Fatalf("parseImgArgs sunset = %q, %d", q, lim)
	}
	q, lim = parseImgArgs("dogs 9")
	if lim != 3 {
		t.Fatalf("parseImgArgs dogs 9 should cap at default, got %d", lim)
	}
}

func TestNormalizeScreenshotURL(t *testing.T) {
	if got := normalizeScreenshotURL("example.com"); got != "https://example.com" {
		t.Fatalf("normalize example.com = %q", got)
	}
	if got := normalizeScreenshotURL("https://example.com/x"); got != "https://example.com/x" {
		t.Fatalf("normalize https url = %q", got)
	}
	if got := normalizeScreenshotURL("not a url"); got != "" {
		t.Fatalf("normalize invalid = %q", got)
	}
}

func TestFormatMovieInfo(t *testing.T) {
	movie := map[string]any{
		"Title": "Inception", "Year": "2010", "Rated": "N/A",
		"Director": "Christopher Nolan", "Poster": "http://x/poster.jpg",
		"Response": "True", "Ratings": []any{},
	}
	out := formatMovieInfo(movie)
	if out == "" {
		t.Fatal("formatMovieInfo returned empty")
	}
	for _, want := range []string{"Inception", "2010", "Christopher Nolan"} {
		if !strings.Contains(out, want) {
			t.Fatalf("formatMovieInfo missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "Rated") || strings.Contains(out, "Poster") || strings.Contains(out, "Ratings") {
		t.Fatalf("formatMovieInfo should skip N/A and excluded fields: %q", out)
	}
}

func TestParseRSS(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>News</title><item><title>First story</title><link>https://example.com/1</link><pubDate>Mon, 01 Jan 2024 00:00:00 GMT</pubDate></item><item><title>Second story</title><link>https://example.com/2</link></item></channel></rss>`)
	items, err := parseRSS(data)
	if err != nil {
		t.Fatalf("parseRSS: %v", err)
	}
	if len(items) != 2 || items[0].Title != "First story" || items[1].Link != "https://example.com/2" {
		t.Fatalf("parseRSS = %+v", items)
	}
}

func TestMergeVideos(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	mkVideo := func(name, color string) string {
		out := filepath.Join(tmp, name)
		cmd := exec.Command("ffmpeg", "-y",
			"-f", "lavfi", "-i", "color=c="+color+":s=320x240:d=1:r=10",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", out)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg make video: %v\n%s", err, out)
		}
		return out
	}
	v1 := mkVideo("1.mp4", "red")
	v2 := mkVideo("2.mp4", "blue")
	merged, err := mergeVideos([]string{v1, v2}, tmp)
	if err != nil {
		t.Fatalf("mergeVideos: %v", err)
	}
	if len(merged) < 1000 {
		t.Fatalf("merged output too small: %d bytes", len(merged))
	}
	if len(merged) < 8 || string(merged[4:8]) != "ftyp" {
		t.Fatalf("merged output is not an mp4 (missing ftyp box)")
	}
	w, h, fps, err := probeVideoDimensions(v1)
	if err != nil || w != 320 || h != 240 || fps != 10 {
		t.Fatalf("probeVideoDimensions = %d, %d, %v, %v", w, h, fps, err)
	}
}

func TestRotateVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	in := filepath.Join(tmp, "in.mp4")
	cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i", "testsrc=s=320x240:d=1:r=10", "-c:v", "libx264", "-pix_fmt", "yuv420p", in)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg make video: %v\n%s", err, out)
	}
	outFile := filepath.Join(tmp, "out.mp4")
	if err := ffmpegFilterFile(in, outFile, "transpose=1", "-c:a", "copy"); err != nil {
		t.Fatalf("rotate ffmpeg: %v", err)
	}
	w, h, _, err := probeVideoDimensions(outFile)
	if err != nil {
		t.Fatalf("probe rotated: %v", err)
	}
	if w != 240 || h != 320 {
		t.Fatalf("rotated dimensions = %dx%d, want 240x320", w, h)
	}
}

func TestBassFilter(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	tmp := t.TempDir()
	in := filepath.Join(tmp, "in.wav")
	cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", in)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg make audio: %v\n%s", err, out)
	}
	outFile := filepath.Join(tmp, "bass.mp3")
	if err := ffmpegAudioFilterFile(in, outFile, "bass=g=10", "-c:a", "libmp3lame", "-q:a", "2"); err != nil {
		t.Fatalf("bass ffmpeg: %v", err)
	}
	st, err := os.Stat(outFile)
	if err != nil || st.Size() < 100 {
		t.Fatalf("bass output missing/small: %v %v", st, err)
	}
}
