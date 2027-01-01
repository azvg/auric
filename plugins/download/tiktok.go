package download

import (
	"auric/plugins/core"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "tiktok",
		Category: "download",
		Func:     tiktokCmd,
	})
}

func tiktokCmd(ctx *core.Context) error {
	link := strings.TrimSpace(ctx.Text)
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !validSocialHost("tiktok", u.Hostname()) {
		ctx.Reply(fmt.Sprintf(core.T().SocialUsage, "tiktok"))
		return nil
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.PostForm("https://www.tikwm.com/api/", url.Values{"url": {link}, "hd": {"1"}})
	if err != nil {
		ctx.Reply(core.T().DlFailed)
		return nil
	}
	var data struct {
		Code int `json:"code"`
		Data struct {
			Title  string   `json:"title"`
			Play   string   `json:"play"`
			HDPlay string   `json:"hdplay"`
			Images []string `json:"images"`
		} `json:"data"`
	}
	err = json.NewDecoder(resp.Body).Decode(&data)
	resp.Body.Close()
	if err != nil || data.Code != 0 {
		ctx.Reply(core.T().DlFailed)
		return nil
	}
	if len(data.Data.Images) > 0 {
		for _, img := range data.Data.Images {
			sendRemoteMedia(ctx, client, img, whatsmeow.MediaImage, "image/jpeg", "")
		}
		return nil
	}
	video := data.Data.HDPlay
	if video == "" {
		video = data.Data.Play
	}
	if video == "" || !sendRemoteMedia(ctx, client, video, whatsmeow.MediaVideo, "video/mp4", "") {
		ctx.Reply(core.T().DlFailed)
	}
	return nil
}

func sendRemoteMedia(ctx *core.Context, client *http.Client, link string, mediaType whatsmeow.MediaType, mimetype, caption string) bool {
	resp, err := client.Get(link)
	if err != nil {
		return false
	}
	buffer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	resp.Body.Close()
	if err != nil || len(buffer) == 0 {
		return false
	}
	uploaded, err := ctx.Client.Upload(context.Background(), buffer, mediaType)
	if err != nil {
		return false
	}
	contextInfo := &waProto.ContextInfo{
		StanzaID:      proto.String(ctx.Event.Info.ID),
		Participant:   proto.String(ctx.Event.Info.Sender.String()),
		QuotedMessage: &waProto.Message{Conversation: proto.String("")},
		RemoteJID:     proto.String(ctx.Event.Info.Chat.String()),
	}
	msg := &waProto.Message{}
	switch mediaType {
	case whatsmeow.MediaImage:
		msg.ImageMessage = &waProto.ImageMessage{
			URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
			MediaKey: uploaded.MediaKey, Mimetype: proto.String(mimetype),
			FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256,
			FileLength: proto.Uint64(uint64(len(buffer))), ContextInfo: contextInfo,
		}
	default:
		msg.VideoMessage = &waProto.VideoMessage{
			URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
			MediaKey: uploaded.MediaKey, Mimetype: proto.String(mimetype),
			FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256,
			FileLength: proto.Uint64(uint64(len(buffer))), Caption: proto.String(caption), ContextInfo: contextInfo,
		}
	}
	_, err = ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, msg)
	return err == nil
}
