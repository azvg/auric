package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "read",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if core.AutoReadMessages.Load() {
					ctx.Reply(core.T().ReadAlreadyOn)
					return nil
				}
				core.AutoReadMessages.Store(true)
				core.BotSettings.SetAutoRead(true)
				core.SaveSettings()
				ctx.Reply(core.T().ReadOn)
			case "off":
				if !core.AutoReadMessages.Load() {
					ctx.Reply(core.T().ReadAlreadyOff)
					return nil
				}
				core.AutoReadMessages.Store(false)
				core.BotSettings.SetAutoRead(false)
				core.SaveSettings()
				ctx.Reply(core.T().ReadOff)
			default:
				status := "off"
				if core.AutoReadMessages.Load() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(core.T().ReadStatus, status))
			}
			return nil
		},
	})
}

func HandleAutoRead(client *whatsmeow.Client, evt *events.Message) {
	if !core.AutoReadMessages.Load() {
		return
	}
	if evt.Info.Chat == types.StatusBroadcastJID {
		return
	}
	client.MarkRead(context.Background(), []types.MessageID{evt.Info.ID}, time.Now(), evt.Info.Chat, evt.Info.Sender)
}

func init() {
	core.RegisterMessageHook(HandleAutoRead)
}
