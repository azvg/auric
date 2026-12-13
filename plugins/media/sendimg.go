package media

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "upload",
		Category: "media",
		Func: func(ctx *core.Context) error {
			url := strings.TrimSpace(ctx.Text)
			if url == "" {
				ctx.Reply(core.T().UploadUsage)
				return nil
			}

			resp, err := http.Get(url)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().UploadFetchFailed, err.Error()))
				return nil
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				ctx.Reply(fmt.Sprintf(core.T().UploadHTTPFailed, resp.StatusCode))
				return nil
			}

			data, err := io.ReadAll(resp.Body)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().UploadReadFailed, err.Error()))
				return nil
			}

			mimetype := resp.Header.Get("Content-Type")
			if idx := strings.Index(mimetype, ";"); idx != -1 {
				mimetype = mimetype[:idx]
			}
			if mimetype == "" {
				mimetype = "application/octet-stream"
			}

			filename := path.Base(url)
			if filename == "" || filename == "/" || filename == "." {
				filename = "file"
			}

			id := ctx.Client.GenerateMessageID()

			switch {
			case strings.HasPrefix(mimetype, "image/"):
				uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().UploadFailed, err.Error()))
					return nil
				}
				core.EnqueueSend(core.SendTask{
					Client: ctx.Client,
					To:     ctx.Event.Info.Chat,
					Msg: &waProto.Message{
						ImageMessage: &waProto.ImageMessage{
							Mimetype:      proto.String(mimetype),
							URL:           proto.String(uploaded.URL),
							DirectPath:    proto.String(uploaded.DirectPath),
							MediaKey:      uploaded.MediaKey,
							FileEncSHA256: uploaded.FileEncSHA256,
							FileSHA256:    uploaded.FileSHA256,
							FileLength:    proto.Uint64(uploaded.FileLength),
						},
					},
					ID: id,
				})

			case strings.HasPrefix(mimetype, "video/"):
				uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaVideo)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().UploadFailed, err.Error()))
					return nil
				}
				core.EnqueueSend(core.SendTask{
					Client: ctx.Client,
					To:     ctx.Event.Info.Chat,
					Msg: &waProto.Message{
						VideoMessage: &waProto.VideoMessage{
							Mimetype:      proto.String(mimetype),
							URL:           proto.String(uploaded.URL),
							DirectPath:    proto.String(uploaded.DirectPath),
							MediaKey:      uploaded.MediaKey,
							FileEncSHA256: uploaded.FileEncSHA256,
							FileSHA256:    uploaded.FileSHA256,
							FileLength:    proto.Uint64(uploaded.FileLength),
							JPEGThumbnail: core.DefaultThumbnail(),
						},
					},
					ID: id,
				})

			case strings.HasPrefix(mimetype, "audio/"):
				uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().UploadFailed, err.Error()))
					return nil
				}
				core.EnqueueSend(core.SendTask{
					Client: ctx.Client,
					To:     ctx.Event.Info.Chat,
					Msg: &waProto.Message{
						AudioMessage: &waProto.AudioMessage{
							Mimetype:      proto.String(mimetype),
							URL:           proto.String(uploaded.URL),
							DirectPath:    proto.String(uploaded.DirectPath),
							MediaKey:      uploaded.MediaKey,
							FileEncSHA256: uploaded.FileEncSHA256,
							FileSHA256:    uploaded.FileSHA256,
							FileLength:    proto.Uint64(uploaded.FileLength),
						},
					},
					ID: id,
				})

			default:
				uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaDocument)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().UploadFailed, err.Error()))
					return nil
				}
				core.EnqueueSend(core.SendTask{
					Client: ctx.Client,
					To:     ctx.Event.Info.Chat,
					Msg: &waProto.Message{
						DocumentMessage: &waProto.DocumentMessage{
							Mimetype:      proto.String(mimetype),
							URL:           proto.String(uploaded.URL),
							DirectPath:    proto.String(uploaded.DirectPath),
							MediaKey:      uploaded.MediaKey,
							FileEncSHA256: uploaded.FileEncSHA256,
							FileSHA256:    uploaded.FileSHA256,
							FileLength:    proto.Uint64(uploaded.FileLength),
							FileName:      proto.String(filename),
						},
					},
					ID: id,
				})
			}
			return nil
		},
	})
}
