package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

func init() {
	core.RegisterCallHook(func(client *whatsmeow.Client, evt *events.CallOffer) {
		if !core.AutoRejectCalls.Load() {
			return
		}
		err := client.RejectCall(context.Background(), evt.From, evt.CallID)
		if err != nil {
		} else {
		}
	})

	core.Register(&core.Command{
		Pattern:  "call",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if core.AutoRejectCalls.Load() {
					ctx.Reply(core.T().AntcallAlreadyOn)
					return nil
				}
				core.AutoRejectCalls.Store(true)
				core.BotSettings.SetCallReject(true)
				core.SaveSettings()
				ctx.Reply(core.T().AntcallOn)
			case "off":
				if !core.AutoRejectCalls.Load() {
					ctx.Reply(core.T().AntcallAlreadyOff)
					return nil
				}
				core.AutoRejectCalls.Store(false)
				core.BotSettings.SetCallReject(false)
				core.SaveSettings()
				ctx.Reply(core.T().AntcallOff)
			default:
				status := "off"
				if core.AutoRejectCalls.Load() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(core.T().AntcallStatus, status))
			}
			return nil
		},
	})
}
