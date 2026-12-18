package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "only",
		IsSudo:   true,
		IsGroup:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
			var target types.JID
			if ci.GetParticipant() != "" {
				target, _ = types.ParseJID(ci.GetParticipant())
			} else if len(ci.GetMentionedJID()) > 0 {
				target, _ = types.ParseJID(ci.GetMentionedJID()[0])
			}
			if target.IsEmpty() {
				ctx.Reply(core.T().OnlyUsage)
				return nil
			}
			target = target.ToNonAD()
			text := strings.TrimSpace(ctx.Text)
			text = strings.TrimSpace(strings.Replace(text, "@"+target.User, "", 1))
			if text == "" {
				text = core.T().OnlyDefault
			}
			if err := sendOnlyTo(ctx.Client, ctx.Event.Info.Chat, target, &waProto.Message{Conversation: proto.String(text)}, "text"); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().OnlyFailed, err.Error()))
			}
			return nil
		},
	})
}

func sendOnlyTo(client *whatsmeow.Client, group, target types.JID, msg *waProto.Message, msgType string) error {
	ctx := context.Background()
	devices, err := client.GetUserDevices(ctx, []types.JID{target})
	if err != nil {
		return err
	}
	if len(devices) == 0 {
		return fmt.Errorf("no devices for %s", target)
	}
	plaintext, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	id := client.GenerateMessageID()
	for _, device := range devices {
		nodes, includeIdentity, err := client.DangerousInternals().EncryptMessageForDevices(ctx, []types.JID{device}, id, plaintext, nil, waBinary.Attrs{})
		if err != nil {
			return err
		}
		if len(nodes) == 0 {
			continue
		}
		enc := nodes[0].GetChildren()[0]
		enc.Attrs["count"] = 1
		if msgType == "media" {
			enc.Attrs["mediatype"] = "image"
		}
		content := []waBinary.Node{enc}
		if includeIdentity {
			content = append(content, client.DangerousInternals().MakeDeviceIdentityNode())
		}
		attrs := waBinary.Attrs{
			"id":            id,
			"to":            group,
			"type":          msgType,
			"participant":   device,
			"device_fanout": false,
			"t":             time.Now().Unix(),
		}
		if target.Server == types.HiddenUserServer {
			attrs["addressing_mode"] = "lid"
		}
		respChan := client.DangerousInternals().WaitResponse(id)
		if err := client.DangerousInternals().SendNode(ctx, waBinary.Node{Tag: "message", Attrs: attrs, Content: content}); err != nil {
			client.DangerousInternals().CancelResponse(id, respChan)
			return err
		}
		select {
		case respNode := <-respChan:
			if code := respNode.AttrGetter().Int("error"); code != 0 {
				return fmt.Errorf("server rejected message: %d", code)
			}
		case <-time.After(20 * time.Second):
			client.DangerousInternals().CancelResponse(id, respChan)
			return fmt.Errorf("message ack timeout")
		}
	}
	return nil
}
