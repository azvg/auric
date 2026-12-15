package misc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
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

var pendingAudio = map[string][]byte{}

type lyricLine struct {
	at   time.Duration
	text string
}

func lyricVideoCmd(ctx *core.Context) error {
	query := strings.TrimSpace(ctx.Text)
	var providedAudio []byte
	if quoted := core.QuotedMsg(ctx); quoted != nil {
		if audio := quoted.GetAudioMessage(); audio != nil {
			providedAudio, _ = ctx.Client.Download(context.Background(), audio)
		} else if doc := quoted.GetDocumentMessage(); doc != nil && strings.HasPrefix(doc.GetMimetype(), "audio/") {
			providedAudio, _ = ctx.Client.Download(context.Background(), doc)
			if query == "" {
				query = strings.TrimSuffix(doc.GetFileName(), ".mp3")
			}
		}
	}
	if query == "" && len(providedAudio) > 0 {
		query = audioTitle(providedAudio)
	}
	if len(providedAudio) > 0 && query == "" {
		pendingAudio[core.SenderKey(ctx.Event)] = providedAudio
		ctx.Reply(core.T().LyricVideoUsage)
		return nil
	}
	if len(providedAudio) == 0 {
		if pending, ok := pendingAudio[core.SenderKey(ctx.Event)]; ok {
			providedAudio = pending
			delete(pendingAudio, core.SenderKey(ctx.Event))
		}
	}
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
	video, err := renderLyricVideo(title, lines, query, providedAudio)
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

func audioTitle(data []byte) string {
	tmp, err := os.CreateTemp("", "auric-audio-*")
	if err != nil {
		return ""
	}
	defer os.Remove(tmp.Name())
	tmp.Write(data)
	tmp.Close()
	out, err := exec.Command("ffprobe", "-v", "quiet", "-show_entries", "format_tags=title,artist", "-of", "default=noprint_wrappers=1", tmp.Name()).Output()
	if err != nil {
		return ""
	}
	var title, artist string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "TAG:title=") {
			title = strings.TrimPrefix(line, "TAG:title=")
		}
		if strings.HasPrefix(line, "TAG:artist=") {
			artist = strings.TrimPrefix(line, "TAG:artist=")
		}
	}
	return strings.TrimSpace(title + " " + artist)
}
