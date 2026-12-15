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
		Pattern:  "lyricvideo",
		Category: "misc",
		Func:     lyricVideoCmd,
	})
	core.Register(&core.Command{
		Pattern:  "lyric2",
		Category: "misc",
		Func:     lyric2Cmd,
	})
}

type lyricLine struct {
	at   time.Duration
	text string
}

func lyricVideoCmd(ctx *core.Context) error {
	return lyricVideoStyleCmd(ctx, themeDefault)
}

func lyric2Cmd(ctx *core.Context) error {
	return lyricVideoStyleCmd(ctx, themeRed)
}

func lyricVideoStyleCmd(ctx *core.Context, theme lyricTheme) error {
	query := strings.TrimSpace(ctx.Text)
	if query == "" {
		if theme == themeRed {
			ctx.Reply(core.T().Lyric2Usage)
		} else {
			ctx.Reply(core.T().LyricVideoUsage)
		}
		return nil
	}
	ctx.Reply(core.T().LyricVideoMaking)
	title, lines, duration, err := fetchSyncedLyrics(query)
	if err != nil || len(lines) == 0 {
		ctx.Reply(fmt.Sprintf(core.T().LyricVideoNotFound, query))
		return nil
	}
	video, err := renderLyricVideoStyle(title, lines, title, duration, theme)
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

func fetchSyncedLyrics(query string) (string, []lyricLine, float64, error) {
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
		lines := parseLRC(r.SyncedLyrics)
		if len(lines) > 0 {
			return r.TrackName + " - " + r.ArtistName, lines, r.Duration, nil
		}
	}
	return "", nil, 0, fmt.Errorf("no synced lyrics")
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
		if at > 45*time.Second {
			break
		}
		lines = append(lines, lyricLine{at: at, text: text})
	}
	return lines
}

func assTime(d time.Duration) string {
	return fmt.Sprintf("%d:%02d:%02d.%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, int(d.Milliseconds()/10)%100)
}
