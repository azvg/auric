package misc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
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
		Pattern:  "lyric2",
		Category: "misc",
		Func:     lyric2Cmd,
	})
}

func lyric2Cmd(ctx *core.Context) error {
	query, opts := l2ParseOptions(ctx.Text)
	if query == "" {
		ctx.Reply(core.T().Lyric2Usage)
		return nil
	}
	ctx.Reply(core.T().LyricVideoMaking)
	title, lines, duration, err := l2FetchSyncedLyrics(query)
	if err != nil || len(lines) == 0 {
		ctx.Reply(fmt.Sprintf(core.T().LyricVideoNotFound, query))
		return nil
	}
	video, err := l2RenderLyricVideo(title, lines, title, duration, opts)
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

func l2FetchSyncedLyrics(query string) (string, []lyricLine, float64, error) {
	api := "https://lrclib.net/api/search?q=" + url.QueryEscape(query)
	resp, err := http.Get(api)
	if err != nil {
		return "", nil, 0, err
	}
	defer resp.Body.Close()
	var results []struct {
		TrackName    string  `json:"trackName"`
		ArtistName   string  `json:"artistName"`
		Duration     float64 `json:"duration"`
		SyncedLyrics string  `json:"syncedLyrics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return "", nil, 0, err
	}
	for _, r := range results {
		if r.SyncedLyrics == "" {
			continue
		}
		lines := l2ParseLRC(r.SyncedLyrics)
		if len(lines) > 0 {
			return r.TrackName + " - " + r.ArtistName, lines, r.Duration, nil
		}
	}
	return "", nil, 0, fmt.Errorf("no synced lyrics")
}

var l2LrcRe = regexp.MustCompile(`\[(\d+):(\d+)(?:\.(\d+))?\](.*)`)

func l2ParseLRC(lrc string) []lyricLine {
	var lines []lyricLine
	for _, raw := range strings.Split(lrc, "\n") {
		m := l2LrcRe.FindStringSubmatch(strings.TrimSpace(raw))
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
		if at > 45*time.Second {
			break
		}
		lines = append(lines, lyricLine{at: at, text: text})
	}
	return lines
}

func l2ParseOptions(text string) (string, l2Options) {
	opts := l2Options{fps: 60}
	fields := strings.Fields(text)
	for len(fields) > 0 {
		switch strings.ToLower(fields[len(fields)-1]) {
		case "hitam", "dark", "black":
			opts.dark = true
		case "putih", "light", "white":
			opts.dark = false
		case "60fps":
			opts.fps = 60
		case "120fps":
			opts.fps = 120
		default:
			return strings.Join(fields, " "), opts
		}
		fields = fields[:len(fields)-1]
	}
	return "", opts
}
