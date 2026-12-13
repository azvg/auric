package plugins

import (
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

func init() {
	RegisterCallHook(func(client *whatsmeow.Client, evt *events.CallOffer) {
		if !AutoRejectCalls.Load() {
			return
		}
		err := client.RejectCall(context.Background(), evt.From, evt.CallID)
		if err != nil {
		} else {
		}
	})

	Register(&Command{
		Pattern:  "call",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if AutoRejectCalls.Load() {
					ctx.Reply(T().AntcallAlreadyOn)
					return nil
				}
				AutoRejectCalls.Store(true)
				BotSettings.SetCallReject(true)
				SaveSettings()
				ctx.Reply(T().AntcallOn)
			case "off":
				if !AutoRejectCalls.Load() {
					ctx.Reply(T().AntcallAlreadyOff)
					return nil
				}
				AutoRejectCalls.Store(false)
				BotSettings.SetCallReject(false)
				SaveSettings()
				ctx.Reply(T().AntcallOff)
			default:
				status := "off"
				if AutoRejectCalls.Load() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(T().AntcallStatus, status))
			}
			return nil
		},
	})
}
