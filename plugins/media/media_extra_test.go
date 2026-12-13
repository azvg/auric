package media

import (
	"auric/plugins/core"
	"os"
	"os/exec"
	"path/filepath"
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
	if !core.PageNumLess("2.jpg", "10.jpg") {
		t.Fatal("2.jpg should sort before 10.jpg")
	}
	if core.PageNumLess("10.jpg", "2.jpg") {
		t.Fatal("10.jpg should sort after 2.jpg")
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
	w, h, fps, err := core.ProbeVideoDimensions(v1)
	if err != nil || w != 320 || h != 240 || fps != 10 {
		t.Fatalf("core.ProbeVideoDimensions = %d, %d, %v, %v", w, h, fps, err)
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
	if err := core.FfmpegFilterFile(in, outFile, "transpose=1", "-c:a", "copy"); err != nil {
		t.Fatalf("rotate ffmpeg: %v", err)
	}
	w, h, _, err := core.ProbeVideoDimensions(outFile)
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
	if err := core.FfmpegAudioFilterFile(in, outFile, "bass=g=10", "-c:a", "libmp3lame", "-q:a", "2"); err != nil {
		t.Fatalf("bass ffmpeg: %v", err)
	}
	st, err := os.Stat(outFile)
	if err != nil || st.Size() < 100 {
		t.Fatalf("bass output missing/small: %v %v", st, err)
	}
}
