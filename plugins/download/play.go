package download

import (
	"auric/plugins/core"
	"bytes"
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
	buffer := fetchPlayAudio(client, ytURL)
	if len(buffer) == 0 {
		ctx.Reply(core.T().PlayFailed)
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

func fetchPlayAudio(client *http.Client, ytURL string) []byte {
	results := make(chan []byte, 1)
	for _, api := range []func(*http.Client, string) string{ytDownloaderAudio} {
		go func(api func(*http.Client, string) string) {
			link := api(client, ytURL)
			if link == "" {
				results <- nil
				return
			}
			req, _ := http.NewRequest(http.MethodGet, link, nil)
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120 Safari/537.36")
			resp, err := client.Do(req)
			if err != nil || resp.StatusCode != http.StatusOK {
				results <- nil
				return
			}
			buffer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
			resp.Body.Close()
			if err != nil || len(buffer) < 10000 {
				results <- nil
				return
			}
			results <- buffer
		}(api)
	}
	for i := 0; i < 1; i++ {
		if buffer := <-results; len(buffer) > 0 {
			return buffer
		}
	}
	return nil
}

func ytDownloaderAudio(client *http.Client, ytURL string) string {
	body, _ := json.Marshal(map[string]string{"url": ytURL})
	req, _ := http.NewRequest(http.MethodPost, "https://ytdownloader.tech/api/resolve", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Prepared struct {
			Views map[string]struct {
				URL string `json:"url"`
			} `json:"views"`
		} `json:"prepared"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil {
		return ""
	}
	link := data.Prepared.Views["m4a:140"].URL
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "/") {
		return "https://ytdownloader.tech" + link
	}
	return link
}
