package utility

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

func init() {
	core.Register(&core.Command{
		Pattern:  "whois",
		Category: "utility",
		Func:     whoisCmd,
	})
}

func whoisCmd(ctx *core.Context) error {
	var targetJID types.JID

	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci.GetParticipant() != "" {
		parsed, err := types.ParseJID(ci.GetParticipant())
		if err == nil {
			targetJID = parsed.ToNonAD()
		}
	} else if len(ci.GetMentionedJID()) > 0 {
		parsed, err := types.ParseJID(ci.GetMentionedJID()[0])
		if err == nil {
			targetJID = parsed.ToNonAD()
		}
	} else if ctx.Text != "" {
		arg := strings.TrimPrefix(strings.TrimSpace(ctx.Text), "+")
		if !strings.Contains(arg, "@") {
			arg += "@s.whatsapp.net"
		}
		parsed, err := types.ParseJID(arg)
		if err == nil {
			targetJID = parsed.ToNonAD()
		}
	}

	if targetJID.IsEmpty() {
		targetJID = ctx.Event.Info.Sender.ToNonAD()
	}

	if targetJID.Server == types.GroupServer {
		gi, err := core.GetCachedGroupInfo(ctx.Client, targetJID)
		if err != nil || gi == nil {
			ctx.Reply(core.T().GroupInfoFailed)
			return nil
		}
		owner := gi.OwnerJID.User
		desc := gi.Topic
		if desc == "" {
			desc = core.T().WhoisNoDescription
		}
		created := gi.GroupCreated.In(time.Local).Format("02 Jan 2006, 15:04")
		ctx.Reply(fmt.Sprintf(core.T().WhoisGroupCaption, gi.Name, owner, len(gi.Participants), created, desc))
		return nil
	}

	infoMap, err := ctx.Client.GetUserInfo(context.Background(), []types.JID{targetJID})
	if err != nil {
		ctx.Reply(core.T().WhoisFailed)
		return nil
	}

	info, ok := infoMap[targetJID]
	if !ok {
		ctx.Reply(core.T().WhoisNotFound)
		return nil
	}

	contact, _ := ctx.Client.Store.Contacts.GetContact(context.Background(), targetJID)
	name := contact.FullName
	if name == "" {
		name = contact.PushName
	}
	if name == "" {
		name = core.T().WhoisUnknownName
	}

	status := info.Status
	if status == "" {
		status = core.T().WhoisNoStatus
	}

	caption := fmt.Sprintf(core.T().WhoisCaption, targetJID.User, name, status, len(info.Devices))

	picInfo, err := ctx.Client.GetProfilePictureInfo(context.Background(), targetJID, &whatsmeow.GetProfilePictureParams{
		Preview: false,
	})

	if err != nil || picInfo == nil {

		ctx.Reply(caption)
		return nil
	}

	resp, err := http.Get(picInfo.URL)
	if err != nil {
		ctx.Reply(caption)
		return nil
	}
	defer resp.Body.Close()
	imgData, err := io.ReadAll(resp.Body)
	if err != nil {
		ctx.Reply(caption)
		return nil
	}

	uploaded, err := ctx.Client.Upload(context.Background(), imgData, whatsmeow.MediaImage)
	if err != nil {
		ctx.Reply(caption)
		return nil
	}

	_ = time.Now()

	id := ctx.Client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(imgData))),
				Mimetype:      proto.String("image/jpeg"),
				Caption:       proto.String(caption),
			},
		},
		ID: id,
	})
	return nil
}
