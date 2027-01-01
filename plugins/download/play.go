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
	downloadURL := youtubeAudio(client, ytURL)
	if downloadURL == "" {
		ctx.Reply(core.T().PlayFailed + " (api)")
		return nil
	}
	audioResp, err := client.Get(downloadURL)
	if err != nil {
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

func ytdlAudio(client *http.Client, ytURL string) string {
	resp, err := client.Get("https://ytdl-neww.vercel.app/api/v2/ytmp3?quality=128&url=" + url.QueryEscape(ytURL))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Success     bool   `json:"success"`
		DownloadURL string `json:"downloadUrl"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil || !data.Success {
		return ""
	}
	return data.DownloadURL
}

func youtubeAudio(client *http.Client, ytURL string) string {
	results := make(chan string, 4)
	go func() { results <- omegaAudio(client, ytURL) }()
	go func() { results <- ytdlAudio(client, ytURL) }()
	go func() { results <- davidAudio(client, ytURL) }()
	go func() { results <- vexoraAudio(client, ytURL) }()
	for i := 0; i < 4; i++ {
		if link := <-results; link != "" {
			return link
		}
	}
	return ""
}

func omegaAudio(client *http.Client, ytURL string) string {
	resp, err := client.Get("https://api.omegatech.app/api/download/YouTube?action=download&url=" + url.QueryEscape(ytURL) + "&type=audio&bitrate=128")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Success bool `json:"success"`
		Data    struct {
			Audio struct {
				MP3 struct {
					DownloadURL string `json:"downloadUrl"`
				} `json:"mp3"`
			} `json:"audio"`
		} `json:"data"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil || !data.Success {
		return ""
	}
	return data.Data.Audio.MP3.DownloadURL
}

func davidAudio(client *http.Client, ytURL string) string {
	resp, err := client.Get("https://apis.davidcyril.name.ng/download/ytmp3?url=" + url.QueryEscape(ytURL))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Success bool `json:"success"`
		Result  struct {
			DownloadURL string `json:"download_url"`
		} `json:"result"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil || !data.Success {
		return ""
	}
	return data.Result.DownloadURL
}

func vexoraAudio(client *http.Client, ytURL string) string {
	resp, err := client.Get("https://vexora-api-orcin.vercel.app/api/ytmp3?url=" + url.QueryEscape(ytURL))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Status bool `json:"status"`
		Result struct {
			AudioDownload string `json:"audio_download"`
		} `json:"result"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil || !data.Status {
		return ""
	}
	return data.Result.AudioDownload
}
