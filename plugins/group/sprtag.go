package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var sprNoTagFlags = map[string]bool{
	"-notag": true, "--notag": true, "notag": true,
	"-pp": true, "--pp": true, "-profile": true, "--profile": true,
	"-noping": true, "-nomention": true,
}

func init() {
	core.Register(&core.Command{
		Pattern:  "sprtag",
		IsSudo:   true,
		IsGroup:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			noTag := false
			var words []string
			for _, arg := range strings.Fields(ctx.Text) {
				if sprNoTagFlags[strings.ToLower(arg)] {
					noTag = true
				} else {
					words = append(words, arg)
				}
			}
			custom := strings.Join(words, " ")
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SprFailed, err.Error()))
				return nil
			}
			ctx.Reply(core.T().SprRunning)
			sent := 0
			var firstErr error
			for _, participant := range group.Participants {
				target := participant.JID.ToNonAD()
				if ctx.Client.Store.ID != nil && target.User == ctx.Client.Store.ID.User {
					continue
				}
				caption := custom
				if caption == "" {
					caption = core.T().SprDefault
				}
				if !noTag {
					caption = "@" + target.User + " " + caption
				}
				if err := sendSprTag(ctx, target, caption, noTag); err == nil {
					sent++
				} else if firstErr == nil {
					firstErr = err
				}
				time.Sleep(300 * time.Millisecond)
			}
			if firstErr != nil {
				ctx.Reply(fmt.Sprintf(core.T().SprDone, sent) + "\n> " + firstErr.Error())
			} else {
				ctx.Reply(fmt.Sprintf(core.T().SprDone, sent))
			}
			return nil
		},
	})
}

func sendSprTag(ctx *core.Context, target types.JID, caption string, noTag bool) error {
	image := core.DefaultThumbnail()
	if info, err := ctx.Client.GetProfilePictureInfo(context.Background(), target, nil); err == nil && info != nil && info.URL != "" {
		if resp, err := http.Get(info.URL); err == nil {
			data, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
			resp.Body.Close()
			if err == nil && len(data) > 0 {
				image = data
			}
		}
	}
	uploaded, err := ctx.Client.Upload(context.Background(), image, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	msg := &waProto.Message{
		ImageMessage: &waProto.ImageMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Mimetype:      proto.String("image/jpeg"),
			Caption:       proto.String(caption),
		},
	}
	if !noTag {
		msg.ImageMessage.ContextInfo = &waProto.ContextInfo{
			MentionedJID: []string{target.String()},
		}
	}
	return sendOnlyTo(ctx.Client, ctx.Event.Info.Chat, target, msg, "media")
}
