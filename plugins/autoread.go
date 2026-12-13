package plugins

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

var autoReadMessages atomic.Bool

func init() {
	Register(&Command{
		Pattern:  "read",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if autoReadMessages.Load() {
					ctx.Reply(T().ReadAlreadyOn)
					return nil
				}
				autoReadMessages.Store(true)
				BotSettings.SetAutoRead(true)
				SaveSettings()
				ctx.Reply(T().ReadOn)
			case "off":
				if !autoReadMessages.Load() {
					ctx.Reply(T().ReadAlreadyOff)
					return nil
				}
				autoReadMessages.Store(false)
				BotSettings.SetAutoRead(false)
				SaveSettings()
				ctx.Reply(T().ReadOff)
			default:
				status := "off"
				if autoReadMessages.Load() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(T().ReadStatus, status))
			}
			return nil
		},
	})
}

func HandleAutoRead(client *whatsmeow.Client, evt *events.Message) {
	if !autoReadMessages.Load() {
		return
	}
	if evt.Info.Chat == types.StatusBroadcastJID {
		return
	}
	client.MarkRead(context.Background(), []types.MessageID{evt.Info.ID}, time.Now(), evt.Info.Chat, evt.Info.Sender)
}

func GetAutoReadEnabled() bool { return autoReadMessages.Load() }

func SetAutoReadEnabled(v bool) { autoReadMessages.Store(v) }

func init() {
	RegisterMessageHook(HandleAutoRead)
}
