package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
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
			if err := sendOnlyTo(ctx.Client, ctx.Event.Info.Chat, target, text); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().OnlyFailed, err.Error()))
			}
			return nil
		},
	})
}

func sendOnlyTo(client *whatsmeow.Client, group, target types.JID, text string) error {
	if client.Store.ID == nil {
		return fmt.Errorf("not logged in")
	}
	ownID := client.Store.ID.ToNonAD()
	if target.Server == types.HiddenUserServer {
		ownID = client.DangerousInternals().GetOwnLID().ToNonAD()
	}
	send := reflect.ValueOf(client.DangerousInternals()).MethodByName("SendGroup")
	if !send.IsValid() {
		return fmt.Errorf("SendGroup unavailable")
	}
	extra := reflect.New(send.Type().In(7)).Elem()
	var ctx context.Context = context.Background()
	id := client.GenerateMessageID()
	respChan := client.DangerousInternals().WaitResponse(id)
	out := send.Call([]reflect.Value{
		reflect.ValueOf(&ctx).Elem(),
		reflect.ValueOf(ownID),
		reflect.ValueOf(group),
		reflect.ValueOf([]types.JID{target, ownID}),
		reflect.ValueOf(id),
		reflect.ValueOf(&waProto.Message{Conversation: proto.String(text)}),
		reflect.ValueOf(&whatsmeow.MessageDebugTimings{}),
		extra,
	})
	if err, _ := out[2].Interface().(error); err != nil {
		client.DangerousInternals().CancelResponse(id, respChan)
		return err
	}
	select {
	case respNode := <-respChan:
		if code := respNode.AttrGetter().Int("error"); code != 0 {
			return fmt.Errorf("server rejected message: %d", code)
		}
		return nil
	case <-time.After(20 * time.Second):
		client.DangerousInternals().CancelResponse(id, respChan)
		return fmt.Errorf("message ack timeout")
	}
}
