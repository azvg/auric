package misc

import (
	"auric/plugins/core"
	"context"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"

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
	all := false
	if strings.HasPrefix(strings.ToLower(text), "all ") {
		all = true
		text = strings.TrimSpace(text[4:])
	}
	if text == "" {
		ctx.Reply(core.T().PayUsage)
		return nil
	}
	var groups []*types.GroupInfo
	if all {
		joined, err := ctx.Client.GetJoinedGroups(context.Background())
		if err != nil {
			return nil
		}
		groups = joined
	} else {
		group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
		if err != nil {
			return nil
		}
		groups = []*types.GroupInfo{group}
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
