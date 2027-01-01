package download

import (
	"auric/plugins/core"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "play",
		Category: "download",
		Func:     playCmd,
	})
}

func playCmd(ctx *core.Context) error {
	query := strings.TrimSpace(ctx.Text)
	if query == "" {
		ctx.Reply(core.T().PlayUsage)
		return nil
	}
	client := &http.Client{Timeout: 60 * time.Second}
	ytURL := query
	if !strings.HasPrefix(query, "http") {
		ytURL = youtubeSearch(client, query)
		if ytURL == "" {
			ctx.Reply(core.T().PlayFailed + " (search)")
			return nil
		}
	}
	downloadURL := ""
	for i := 0; i < 3 && downloadURL == ""; i++ {
		downloadURL, _ = omegaAudio(client, ytURL)
	}
	if downloadURL == "" {
		ctx.Reply(core.T().PlayFailed + " (api)")
		return nil
	}
	req, _ := http.NewRequest(http.MethodGet, downloadURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120 Safari/537.36")
	audioResp, err := client.Do(req)
	if err != nil || audioResp.StatusCode != http.StatusOK {
		ctx.Reply(core.T().PlayFailed + " (audio)")
		return nil
	}
	buffer, err := io.ReadAll(io.LimitReader(audioResp.Body, 64<<20))
	audioResp.Body.Close()
	if err != nil || len(buffer) == 0 {
		ctx.Reply(core.T().PlayFailed + " (audio)")
		return nil
	}
	uploaded, err := ctx.Client.Upload(context.Background(), buffer, whatsmeow.MediaAudio)
	if err != nil {
		ctx.Reply(core.T().PlayFailed + " (upload)")
		return nil
	}
	seconds := uint32(0)
	_, err = ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, &waProto.Message{
		AudioMessage: &waProto.AudioMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String("audio/mpeg"),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(buffer))),
			Seconds:       &seconds,
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(ctx.Event.Info.ID),
				Participant:   proto.String(ctx.Event.Info.Sender.String()),
				QuotedMessage: &waProto.Message{Conversation: proto.String("")},
				RemoteJID:     proto.String(ctx.Event.Info.Chat.String()),
			},
		},
	})
	if err != nil {
		ctx.Reply(core.T().PlayFailed)
	}
	return nil
}

func youtubeSearch(client *http.Client, query string) string {
	req, _ := http.NewRequest(http.MethodGet, "https://www.youtube.com/results?search_query="+url.QueryEscape(query), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	match := regexp.MustCompile(`"videoId":"([A-Za-z0-9_-]{11})"`).FindSubmatch(body)
	if match == nil {
		return ""
	}
	return "https://www.youtube.com/watch?v=" + string(match[1])
}

func omegaAudio(client *http.Client, ytURL string) (string, string) {
	resp, err := client.Get("https://api.omegatech.app/api/download/ytmp3?url=" + url.QueryEscape(ytURL))
	if err != nil {
		return "", err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var data struct {
		Success bool `json:"success"`
		Data    struct {
			DownloadURL string `json:"downloadUrl"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &data) != nil || !data.Success || data.Data.DownloadURL == "" {
		return "", string(body)
	}
	return data.Data.DownloadURL, ""
}
