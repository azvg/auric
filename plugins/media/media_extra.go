package media

import (
	"auric/plugins/core"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func init() {
	core.Register(&core.Command{Pattern: "rotate", Category: "media", Func: rotateCmd})
	core.Register(&core.Command{Pattern: "photo", Category: "media", Func: photoCmd})
	core.Register(&core.Command{Pattern: "reverse", Category: "media", Func: reverseCmd})
	core.Register(&core.Command{Pattern: "cut", Category: "media", Func: cutCmd})
	core.Register(&core.Command{Pattern: "page", Category: "media", Func: pageCmd})
	core.Register(&core.Command{Pattern: "pdf", Category: "media", Func: pdfCmd})
	core.Register(&core.Command{Pattern: "merge", Category: "media", Func: mergeCmd})
	core.Register(&core.Command{Pattern: "bass", Category: "media", Func: bassCmd})
	core.Register(&core.Command{Pattern: "treble", Category: "media", Func: trebleCmd})
}

func rotateFilter(mode string) (string, bool) {
	switch mode {
	case "right":
		return "transpose=1", true
	case "left":
		return "transpose=2", true
	case "flip":
		return "transpose=2,transpose=2", true
	}
	return "", false
}

func rotateCmd(ctx *core.Context) error {
	mode := strings.ToLower(strings.TrimSpace(ctx.Text))
	filter, ok := rotateFilter(mode)
	if !ok {
		ctx.Reply(core.T().RotateUsage)
		return nil
	}
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaVideo {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}
	ctx.Reply(core.T().MediaProcessing)
	tmp, err := os.MkdirTemp("", "auric-rotate-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input.mp4")
	outFile := filepath.Join(tmp, "rotated.mp4")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.FfmpegFilterFile(inFile, outFile, filter, "-c:a", "copy"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendVideoBytes(ctx, out, "video/mp4"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func photoCmd(ctx *core.Context) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaSticker || core.QuotedIsAnimatedSticker(ctx) {
		ctx.Reply(core.T().PhotoUsage)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-photo-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input.webp")
	outFile := filepath.Join(tmp, "photo.png")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.FfmpegConvert(inFile, outFile); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendImageBytes(ctx, out, "image/png", ""); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func reverseCmd(ctx *core.Context) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaVideo && kind != core.QuotedMediaAudio {
		ctx.Reply(core.T().ReverseUsage)
		return nil
	}
	ctx.Reply(core.T().MediaProcessing)
	tmp, err := os.MkdirTemp("", "auric-reverse-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind == core.QuotedMediaVideo {
		outFile := filepath.Join(tmp, "reversed.mp4")
		if err := core.RunFFmpeg("-y", "-i", inFile, "-vf", "reverse", "-af", "areverse", outFile); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
		out, err := os.ReadFile(outFile)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
		if err := core.SendVideoBytes(ctx, out, "video/mp4"); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		}
		return nil
	}
	outFile := filepath.Join(tmp, "reversed.mp3")
	if err := core.FfmpegAudioFilterFile(inFile, outFile, "areverse", "-c:a", "libmp3lame", "-q:a", "2"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendAudioBytes(ctx, out, "audio/mpeg", false); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func parseCutArgs(text string) (start, duration string, ok bool) {
	parts := strings.Split(text, ";")
	if len(parts) != 2 {
		return "", "", false
	}
	start = strings.TrimSpace(parts[0])
	duration = strings.TrimSpace(parts[1])
	if start == "" || duration == "" {
		return "", "", false
	}
	if _, err := strconv.ParseFloat(start, 64); err != nil {
		return "", "", false
	}
	if _, err := strconv.ParseFloat(duration, 64); err != nil {
		return "", "", false
	}
	return start, duration, true
}

func cutCmd(ctx *core.Context) error {
	start, duration, ok := parseCutArgs(ctx.Text)
	if !ok {
		ctx.Reply(core.T().CutUsage)
		return nil
	}
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaVideo && kind != core.QuotedMediaAudio {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-cut-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "cut.mp3")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.RunFFmpeg("-y", "-ss", start, "-t", duration, "-i", inFile, "-c:a", "libmp3lame", "-q:a", "2", outFile); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendAudioBytes(ctx, out, "audio/mpeg", false); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func pageCmd(ctx *core.Context) error {
	num := strings.TrimSpace(ctx.Text)
	if num == "" {
		ctx.Reply(core.T().PageUsage)
		return nil
	}
	if _, err := strconv.Atoi(num); err != nil {
		ctx.Reply(core.T().PageUsage)
		return nil
	}
	data, kind, mimetype, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaImage {
		ctx.Reply(core.T().PageUsage)
		return nil
	}
	dir := core.ChatStateDir("auric-pdf", ctx.Event.Info.Chat.String())
	if err := os.MkdirAll(dir, 0755); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, num+core.ExtForMimetype(mimetype, ".jpg")), data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	ctx.Reply(fmt.Sprintf(core.T().PageAdded, num))
	return nil
}

func pdfCmd(ctx *core.Context) error {
	name := strings.TrimSpace(ctx.Text)
	if name == "" {
		ctx.Reply(core.T().PdfUsage)
		return nil
	}
	dir := core.ChatStateDir("auric-pdf", ctx.Event.Info.Chat.String())
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		ctx.Reply(core.T().PdfEmpty)
		return nil
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	if len(paths) == 0 {
		ctx.Reply(core.T().PdfEmpty)
		return nil
	}
	ctx.Reply(core.T().MediaProcessing)
	pdfBytes, err := core.PdfFromImages(paths)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	if err := core.SendDocumentBytes(ctx, pdfBytes, "application/pdf", name); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	_ = os.RemoveAll(dir)
	return nil
}

func mergeCmd(ctx *core.Context) error {
	dir := core.ChatStateDir("auric-merge", ctx.Event.Info.Chat.String())
	num := strings.TrimSpace(ctx.Text)
	if num != "" {
		if _, err := strconv.Atoi(num); err != nil {
			ctx.Reply(core.T().MergeUsage)
			return nil
		}
		data, kind, _, err := core.DownloadQuotedMedia(ctx)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
		if kind != core.QuotedMediaVideo {
			ctx.Reply(core.T().MergeUsage)
			return nil
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
		if err := os.WriteFile(filepath.Join(dir, num+".mp4"), data, 0600); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
		ctx.Reply(fmt.Sprintf(core.T().MergeAdded, num))
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		ctx.Reply(core.T().MergeEmpty)
		return nil
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), "norm_") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	if len(files) == 0 {
		ctx.Reply(core.T().MergeEmpty)
		return nil
	}
	sort.Slice(files, func(i, j int) bool { return core.PageNumLess(files[i], files[j]) })
	ctx.Reply(fmt.Sprintf(core.T().MergeMerging, len(files)))
	merged, err := mergeVideos(files, dir)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendVideoBytes(ctx, merged, "video/mp4"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	_ = os.RemoveAll(dir)
	return nil
}

func mergeVideos(files []string, dir string) ([]byte, error) {
	type dims struct {
		w, h int
		fps  float64
	}
	meta := make([]dims, len(files))
	maxW, maxH := 0, 0
	maxFPS := 0.0
	for i, f := range files {
		w, h, fps, err := core.ProbeVideoDimensions(f)
		if err != nil {
			return nil, err
		}
		meta[i] = dims{w, h, fps}
		if w*h > maxW*maxH {
			maxW, maxH = w, h
		}
		if fps > maxFPS {
			maxFPS = fps
		}
	}
	if maxFPS < 1 {
		maxFPS = 30
	}
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%d", maxW, maxH, maxW, maxH, int(maxFPS+0.5))
	normFiles := make([]string, 0, len(files))
	for i, src := range files {
		norm := filepath.Join(dir, fmt.Sprintf("norm_%d.mp4", i))
		args := []string{"-y", "-i", src}
		audioMap := "0:a:0"
		if !core.HasAudioStream(src) {
			args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
			audioMap = "1:a:0"
		}
		args = append(args, "-vf", filter, "-map", "0:v:0", "-map", audioMap,
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-ar", "48000", "-ac", "2", "-b:a", "192k", "-shortest", norm)
		if err := core.RunFFmpeg(args...); err != nil {
			return nil, err
		}
		normFiles = append(normFiles, norm)
	}
	listFile := filepath.Join(dir, "video.txt")
	var list strings.Builder
	for _, f := range normFiles {
		fmt.Fprintf(&list, "file '%s'\n", f)
	}
	if err := os.WriteFile(listFile, []byte(list.String()), 0600); err != nil {
		return nil, err
	}
	outFile := filepath.Join(dir, "merged.mp4")
	if err := core.RunFFmpeg("-y", "-f", "concat", "-safe", "0", "-i", listFile, "-c", "copy", outFile); err != nil {
		return nil, err
	}
	return os.ReadFile(outFile)
}

func parseGain(text, def string) (string, bool) {
	gain := strings.TrimSpace(text)
	if gain == "" {
		return def, true
	}
	f, err := strconv.ParseFloat(gain, 64)
	if err != nil || f < -40 || f > 40 {
		return "", false
	}
	return strconv.FormatFloat(f, 'f', -1, 64), true
}

func bassCmd(ctx *core.Context) error {
	gain, ok := parseGain(ctx.Text, "10")
	if !ok {
		ctx.Reply(core.T().BassUsage)
		return nil
	}
	return audioFilterCmd(ctx, "bass=g="+gain, "bass.mp3")
}

func trebleCmd(ctx *core.Context) error {
	gain, ok := parseGain(ctx.Text, "10")
	if !ok {
		ctx.Reply(core.T().TrebleUsage)
		return nil
	}
	return audioFilterCmd(ctx, "treble=g="+gain, "treble.mp3")
}

func audioFilterCmd(ctx *core.Context, filter, outName string) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaVideo && kind != core.QuotedMediaAudio {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-audiofilter-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, outName)
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.FfmpegAudioFilterFile(inFile, outFile, filter, "-c:a", "libmp3lame", "-q:a", "2"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendAudioBytes(ctx, out, "audio/mpeg", false); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}
