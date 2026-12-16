package misc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"auric/plugins/core"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "lyric3",
		Category: "misc",
		Func:     lyric3Cmd,
	})
}

var lyric3RangeRe = regexp.MustCompile(`(\d{1,2}:\d{2})\s*-\s*(\d{1,2}:\d{2})$`)

func lyric3Cmd(ctx *core.Context) error {
	text := strings.TrimSpace(ctx.Text)
	duration := "00:00 - 00:30"
	if m := lyric3RangeRe.FindStringSubmatch(text); m != nil {
		duration = m[1] + " - " + m[2]
		text = strings.TrimSpace(text[:len(text)-len(m[0])])
	}
	if text == "" {
		ctx.Reply(core.T().Lyric3Usage)
		return nil
	}
	ctx.Reply(core.T().LyricVideoMaking)
	video, caption, err := fetchLyric3Video(text, duration)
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
				Caption:       proto.String(caption),
			},
		},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func fetchLyric3Video(query, duration string) ([]byte, string, error) {
	key := os.Getenv("LYRICSDEV_KEY")
	if key == "" {
		key = "lyricsdev"
	}
	api := "https://lyricsdev.rizkyrohan.ai.id/api/lyricsdev?q=" + url.QueryEscape(query) + "&duration=" + url.QueryEscape(duration)
	req, err := http.NewRequest(http.MethodGet, api, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("x-api-key", key)
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	var out struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Result  struct {
			VideoURL    string `json:"videoUrl"`
			TitleSong   string `json:"titleSong"`
			ArtistsSong string `json:"artistsSong"`
			Duration    string `json:"duration"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, "", err
	}
	if !out.Status || out.Result.VideoURL == "" {
		msg := strings.TrimSpace(out.Message)
		if msg == "" {
			msg = resp.Status
		}
		if len(msg) > 120 {
			msg = msg[:120]
		}
		return nil, "", fmt.Errorf("%s", msg)
	}
	videoResp, err := client.Get(out.Result.VideoURL)
	if err != nil {
		return nil, "", err
	}
	defer videoResp.Body.Close()
	if videoResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s", videoResp.Status)
	}
	video, err := io.ReadAll(videoResp.Body)
	if err != nil {
		return nil, "", err
	}
	if len(video) == 0 {
		return nil, "", fmt.Errorf("empty video")
	}
	caption := out.Result.TitleSong
	if out.Result.ArtistsSong != "" {
		caption += " - " + out.Result.ArtistsSong
	}
	if caption == "" {
		caption = query
	}
	return video, caption, nil
}
