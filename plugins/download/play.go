package download

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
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
		Pattern:  "play",
		Category: "download",
		Func: func(ctx *core.Context) error {
			query := strings.TrimSpace(ctx.Text)
			if query == "" {
				ctx.Reply(core.T().PlayUsage)
				return nil
			}
			ytURL := query
			if !strings.HasPrefix(query, "http") {
				client := &http.Client{Timeout: 30 * time.Second}
				req, _ := http.NewRequest(http.MethodGet, "https://www.youtube.com/results?search_query="+url.QueryEscape(query), nil)
				req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36")
				resp, err := client.Do(req)
				if err != nil {
					ctx.Reply(core.T().PlayFailed + " (search)")
					return nil
				}
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
				resp.Body.Close()
				match := regexp.MustCompile(`"videoId":"([A-Za-z0-9_-]{11})"`).FindSubmatch(body)
				if match == nil {
					ctx.Reply(core.T().PlayFailed + " (search)")
					return nil
				}
				ytURL = "https://www.youtube.com/watch?v=" + string(match[1])
			}
			apiURL := "https://api.omegatech.app/api/download/YouTube?action=download&url=" + url.QueryEscape(ytURL) + "&type=audio&bitrate=128"
			client := &http.Client{Timeout: 60 * time.Second}
			resp, err := client.Get(apiURL)
			if err != nil {
				ctx.Reply(core.T().PlayFailed + " (api)")
				return nil
			}
			var data struct {
				Success bool `json:"success"`
				Data    struct {
					Title string `json:"title"`
					Audio struct {
						MP3 struct {
							DownloadURL string `json:"downloadUrl"`
						} `json:"mp3"`
					} `json:"audio"`
				} `json:"data"`
			}
			err = json.NewDecoder(resp.Body).Decode(&data)
			resp.Body.Close()
			downloadURL := data.Data.Audio.MP3.DownloadURL
			if err != nil || !data.Success || downloadURL == "" {
				downloadURL = vexoraAudio(client, ytURL)
			}
			if downloadURL == "" {
				ctx.Reply(core.T().PlayFailed + " (api-result)")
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
				ctx.Reply(core.T().PlayFailed + " (upload)")
				return nil
			}
			uploaded, err := ctx.Client.Upload(context.Background(), buffer, whatsmeow.MediaAudio)
			if err != nil {
				ctx.Reply(core.T().PlayFailed + " (send)")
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
				},
			})
			if err != nil {
				ctx.Reply(core.T().PlayFailed)
			}
			return nil
		},
	})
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
