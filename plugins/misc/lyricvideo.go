package misc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"auric/plugins/core"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "lyricvideo",
		Category: "misc",
		Func:     lyricVideoCmd,
	})
}

type lyricLine struct {
	at   time.Duration
	text string
}

func lyricVideoCmd(ctx *core.Context) error {
	query := strings.TrimSpace(ctx.Text)
	if query == "" {
		ctx.Reply(core.T().LyricVideoUsage)
		return nil
	}
	ctx.Reply(core.T().LyricVideoMaking)
	title, lines, err := fetchSyncedLyrics(query)
	if err != nil || len(lines) == 0 {
		ctx.Reply(fmt.Sprintf(core.T().LyricVideoNotFound, query))
		return nil
	}
	video, err := renderLyricVideo(title, lines, query)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().LyricVideoFailed, err.Error()))
		return nil
	}
	uploaded, err := ctx.Client.Upload(context.Background(), video, whatsmeow.MediaVideo)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().LyricVideoFailed, err.Error()))
		return nil
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{
			VideoMessage: &waProto.VideoMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(video))),
				Mimetype:      proto.String("video/mp4"),
				Caption:       proto.String(title),
			},
		},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func fetchSyncedLyrics(query string) (string, []lyricLine, error) {
	api := "https://lrclib.net/api/search?q=" + url.QueryEscape(query)
	resp, err := http.Get(api)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	var results []struct {
		TrackName    string `json:"trackName"`
		ArtistName   string `json:"artistName"`
		SyncedLyrics string `json:"syncedLyrics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return "", nil, err
	}
	for _, r := range results {
		if r.SyncedLyrics == "" {
			continue
		}
		lines := parseLRC(r.SyncedLyrics)
		if len(lines) > 0 {
			return r.TrackName + " - " + r.ArtistName, lines, nil
		}
	}
	return "", nil, fmt.Errorf("no synced lyrics")
}

var lrcRe = regexp.MustCompile(`\[(\d+):(\d+)(?:\.(\d+))?\](.*)`)

func parseLRC(lrc string) []lyricLine {
	var lines []lyricLine
	for _, raw := range strings.Split(lrc, "\n") {
		m := lrcRe.FindStringSubmatch(strings.TrimSpace(raw))
		if m == nil {
			continue
		}
		text := strings.TrimSpace(m[4])
		if text == "" {
			continue
		}
		min, _ := strconv.Atoi(m[1])
		sec, _ := strconv.Atoi(m[2])
		ms := 0
		if m[3] != "" {
			ms, _ = strconv.Atoi((m[3] + "00")[:3])
		}
		at := time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond
		if at > 60*time.Second {
			break
		}
		lines = append(lines, lyricLine{at: at, text: text})
	}
	return lines
}

func assTime(d time.Duration) string {
	return fmt.Sprintf("%d:%02d:%02d.%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, int(d.Milliseconds()/10)%100)
}

var neonColors = []string{"00FFCC", "00CCFF", "0077FF", "00FFFF", "FF77AA", "AA66FF", "66FF66"}

var codeWrappers = [][2]string{
	{"const ", " = "},
	{"if (", ") await"},
	{"await ", "();"},
	{"let cause = ", " ??"},
	{"return ", ";"},
	{"pick.up(", ");"},
}

func colorWords(text string, seed int) string {
	text = strings.ReplaceAll(strings.ToLower(text), "'", "")
	words := strings.Fields(text)
	var b strings.Builder
	for i, word := range words {
		b.WriteString(fmt.Sprintf("{\\c&H00%s&}%s{\\c&H00888888&}.", neonColors[(seed+i)%len(neonColors)], strings.ReplaceAll(word, ",", "")))
	}
	return strings.TrimSpace(b.String())
}

func renderLyricVideo(title string, lines []lyricLine, query string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "auric-lyricvideo-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	var b strings.Builder
	b.WriteString("[Script Info]\nScriptType: v4.00+\nPlayResX: 720\nPlayResY: 1280\n\n")
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	b.WriteString("Style: Code,monospace,64,&H00FFFFFF,&H00FFFFFF,&H00000000,&H00000000,1,0,0,0,100,100,0,0,1,2,0,4,30,30,0,1\n")
	b.WriteString("Style: Dim,monospace,56,&H00555555,&H00555555,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,0,0,4,30,30,0,1\n")
	b.WriteString("Style: Bar,monospace,52,&H00222222,&H00222222,&H00222222,&H00222222,0,0,0,0,100,100,0,0,1,0,0,4,0,0,0,1\n\n")
	b.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	end := lines[len(lines)-1].at + 4*time.Second
	for i, line := range lines {
		lineEnd := end
		if i+1 < len(lines) {
			lineEnd = lines[i+1].at
		}
		for back := 3; back >= 1; back-- {
			if i-back < 0 {
				continue
			}
			prev := lines[i-back]
			wrap := codeWrappers[(i-back)%len(codeWrappers)]
			y := 640 - back*90
			b.WriteString(fmt.Sprintf("Dialogue: 0,%s,%s,Dim,,0,0,0,,{\\pos(-30,%d)\\frz-4\\alpha&H66&}%s%s%s\n",
				assTime(line.at), assTime(lineEnd), y, wrap[0], colorWords(prev.text, i-back), wrap[1]))
		}
		wrap := codeWrappers[i%len(codeWrappers)]
		b.WriteString(fmt.Sprintf("Dialogue: 0,%s,%s,Bar,,0,0,0,,{\\pos(0,600)\\frz-4\\p1}m 0 0 l 760 0 l 760 84 l 0 84{\\p0}\n",
			assTime(line.at), assTime(lineEnd)))
		words := strings.Fields(line.text)
		span := lineEnd - line.at
		for w := 1; w <= len(words); w++ {
			wordStart := line.at + span*time.Duration(w-1)/time.Duration(len(words))
			wordEnd := lineEnd
			if w < len(words) {
				wordEnd = line.at + span*time.Duration(w)/time.Duration(len(words))
			}
			partial := colorWords(strings.Join(words[:w], " "), i)
			b.WriteString(fmt.Sprintf("Dialogue: 1,%s,%s,Code,,0,0,0,,{\\pos(-30,640)\\frz-4\\blur2}{\\c&H0000FFCC&}%s%s{\\c&H00FFFFFF&}|{\\c&H0000FFCC&}%s\n",
				assTime(wordStart), assTime(wordEnd), wrap[0], partial, wrap[1]))
		}
	}
	assFile := filepath.Join(tmp, "lyrics.ass")
	if err := os.WriteFile(assFile, []byte(b.String()), 0600); err != nil {
		return nil, err
	}
	outFile := filepath.Join(tmp, "video.mp4")
	duration := strconv.Itoa(int(end.Seconds()) + 1)
	audioFile := filepath.Join(tmp, "audio.m4a")
	audioCmd := exec.Command("yt-dlp", "-f", "bestaudio[ext=m4a]/bestaudio", "-o", audioFile, "ytsearch1:"+query)
	args := []string{"-y", "-f", "lavfi", "-i", "color=c=black:s=720x1280:r=30:d=" + duration}
	if audioCmd.Run() == nil {
		args = append(args, "-i", audioFile, "-map", "0:v", "-map", "1:a", "-c:a", "aac", "-shortest")
	}
	args = append(args, "-vf", "ass="+assFile, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-t", duration, outFile)
	cmd := exec.Command("ffmpeg", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return nil, fmt.Errorf("ffmpeg: %s", lines[len(lines)-1])
	}
	return os.ReadFile(outFile)
}
