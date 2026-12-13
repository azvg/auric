package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func init() {
	Register(&Command{
		Pattern:  "read",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if AutoReadMessages.Load() {
					ctx.Reply(T().ReadAlreadyOn)
					return nil
				}
				AutoReadMessages.Store(true)
				BotSettings.SetAutoRead(true)
				SaveSettings()
				ctx.Reply(T().ReadOn)
			case "off":
				if !AutoReadMessages.Load() {
					ctx.Reply(T().ReadAlreadyOff)
					return nil
				}
				AutoReadMessages.Store(false)
				BotSettings.SetAutoRead(false)
				SaveSettings()
				ctx.Reply(T().ReadOff)
			default:
				status := "off"
				if AutoReadMessages.Load() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(T().ReadStatus, status))
			}
			return nil
		},
	})
}

func HandleAutoRead(client *whatsmeow.Client, evt *events.Message) {
	if !AutoReadMessages.Load() {
		return
	}
	if evt.Info.Chat == types.StatusBroadcastJID {
		return
	}
	client.MarkRead(context.Background(), []types.MessageID{evt.Info.ID}, time.Now(), evt.Info.Chat, evt.Info.Sender)
}

func init() {
	RegisterMessageHook(HandleAutoRead)
}
