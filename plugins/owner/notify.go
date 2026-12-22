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
			keyID := string(ctx.Event.Info.ID)
			keyFromMe := false
			if target.String() != ctx.Event.Info.Chat.String() {
				seed, err := ctx.Client.SendMessage(context.Background(), target, &waProto.Message{
					Conversation: proto.String("\u200b"),
				})
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().NotifyFailed, err.Error()))
					return nil
				}
				keyID = string(seed.ID)
				keyFromMe = true
				defer core.RevokeMsg(ctx.Client, target, types.EmptyJID, keyID)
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
							ID:        proto.String(keyID),
							FromMe:    proto.Bool(keyFromMe),
						},
						Text:              proto.String(""),
						SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
					},
				}
				if _, err := ctx.Client.SendMessage(context.Background(), target, msg, whatsmeow.SendRequestExtra{}); err != nil {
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
