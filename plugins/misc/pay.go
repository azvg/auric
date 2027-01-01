package misc

import (
	"auric/plugins/core"
	"context"
	"strings"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "pay",
		IsSudo:   true,
		Category: "misc",
		Func:     payCmd,
	})
}

func payCmd(ctx *core.Context) error {
	text := strings.TrimSpace(ctx.Text)
	if text == "" {
		ctx.Reply(core.T().PayUsage)
		return nil
	}
	groups, err := ctx.Client.GetJoinedGroups(context.Background())
	if err != nil {
		return nil
	}
	for _, group := range groups {
		mentions := make([]string, 0, len(group.Participants))
		for _, participant := range group.Participants {
			mentions = append(mentions, participant.JID.String())
		}
		msg := &waProto.Message{
			RequestPaymentMessage: &waProto.RequestPaymentMessage{
				CurrencyCodeIso4217: proto.String("BRL"),
				Amount1000:          proto.Uint64(0),
				ExpiryTimestamp:     proto.Int64(0),
				Amount: &waProto.Money{
					Value:        proto.Int64(0),
					Offset:       proto.Uint32(1000),
					CurrencyCode: proto.String("BRL"),
				},
				NoteMessage: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text: proto.String(text),
						ContextInfo: &waProto.ContextInfo{
							MentionedJID: mentions,
						},
					},
				},
			},
		}
		_, _ = ctx.Client.SendMessage(context.Background(), group.JID, msg)
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}
