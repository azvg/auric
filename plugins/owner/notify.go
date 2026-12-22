package owner

import (
	"auric/plugins/core"
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waAICommon "go.mau.fi/whatsmeow/proto/waAICommon"
	waCommon "go.mau.fi/whatsmeow/proto/waCommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "notify",
		IsOwner:  true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			args := strings.Fields(ctx.Text)
			if len(args) == 0 {
				ctx.Reply(core.T().NotifyUsage)
				return nil
			}
			count, err := strconv.Atoi(args[0])
			if err != nil || count < 1 {
				ctx.Reply(core.T().NotifyUsage)
				return nil
			}
			if count > 20 {
				count = 20
			}
			target := ctx.Event.Info.Chat
			delay := time.Second
			for _, arg := range args[1:] {
				if arg == "here" {
					target = ctx.Event.Info.Chat
				} else if ms, err := strconv.Atoi(arg); err == nil && len(arg) >= 3 && !strings.Contains(arg, "@") && ms < 100000 {
					if ms < 1000 {
						ms = 1000
					}
					delay = time.Duration(ms) * time.Millisecond
				} else if strings.Contains(arg, "@") {
					jid, err := types.ParseJID(arg)
					if err != nil {
						ctx.Reply(core.T().NotifyInvalid)
						return nil
					}
					target = jid
				} else {
					number := strings.Map(func(r rune) rune {
						if r >= '0' && r <= '9' {
							return r
						}
						return -1
					}, arg)
					if number == "" {
						ctx.Reply(core.T().NotifyInvalid)
						return nil
					}
					target = types.NewJID(number, types.DefaultUserServer)
				}
			}
			for i := 0; i < count; i++ {
				secret := make([]byte, 32)
				rand.Read(secret)
				msg := &waProto.Message{
					MessageContextInfo: &waProto.MessageContextInfo{
						MessageSecret: secret,
						BotMetadata: &waAICommon.BotMetadata{
							SessionTransparencyMetadata: &waAICommon.SessionTransparencyMetadata{
								DisclaimerText:          proto.String("~ let me know"),
								HcaID:                   proto.String(fmt.Sprintf("hca_%d", time.Now().UnixMilli())),
								SessionTransparencyType: waAICommon.SessionTransparencyType_NY_AI_SAFETY_DISCLAIMER.Enum(),
							},
						},
					},
					ReactionMessage: &waProto.ReactionMessage{
						Key: &waCommon.MessageKey{
							RemoteJID: proto.String(target.String()),
							ID:        proto.String(string(ctx.Event.Info.ID)),
							FromMe:    proto.Bool(false),
						},
						Text:              proto.String(""),
						SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
					},
				}
				if err := sendNotify(ctx.Client, target, msg); err != nil {
					ctx.Reply(fmt.Sprintf(core.T().NotifyFailed, err.Error()))
					return nil
				}
				if i < count-1 {
					time.Sleep(delay)
				}
			}
			return nil
		},
	})
}

func sendNotify(client *whatsmeow.Client, target types.JID, msg *waProto.Message) error {
	ctx := context.Background()
	if target.Server == types.GroupServer {
		_, err := client.SendMessage(ctx, target, msg, whatsmeow.SendRequestExtra{})
		return err
	}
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
	nodes, includeIdentity, err := client.DangerousInternals().EncryptMessageForDevices(ctx, devices, id, plaintext, nil, waBinary.Attrs{"decrypt-fail": "hide"})
	if err != nil {
		return err
	}
	content := []waBinary.Node{{Tag: "participants", Content: nodes}}
	if includeIdentity {
		content = append(content, client.DangerousInternals().MakeDeviceIdentityNode())
	}
	respChan := client.DangerousInternals().WaitResponse(id)
	node := waBinary.Node{
		Tag:     "message",
		Attrs:   waBinary.Attrs{"id": id, "to": target, "type": "reaction"},
		Content: content,
	}
	if err := client.DangerousInternals().SendNode(ctx, node); err != nil {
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
	return nil
}
