package owner

import (
	"auric/plugins/core"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "afk",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			args := ctx.Args
			if len(args) == 0 {
				ctx.Reply(core.MenuHeader("afk") + core.T().AfkUsage)
				return nil
			}
			sub := strings.ToLower(args[0])

			userKey := core.OwnerPhone
			if userKey == "" {
				userKey = ctx.Event.Info.Sender.User
			}
			switch sub {
			case "on":
				existing := core.GetAFK(userKey)
				msg := ""
				if existing != nil {
					msg = existing.Message
				}
				core.SetAFK(userKey, msg)
				ctx.Reply(core.T().AFKEnabled)
			case "off":
				if core.GetAFK(userKey) == nil {
					ctx.Reply(core.T().AFKNotActive)
					return nil
				}
				core.ClearAFK(userKey)
				ctx.Reply(core.T().AFKOff)
			case "set":
				msg := strings.TrimSpace(strings.TrimPrefix(ctx.Text, args[0]))
				if msg == "" {
					ctx.Reply(core.T().AFKSetUsage)
					return nil
				}
				core.SetAFK(userKey, msg)
				ctx.Reply(fmt.Sprintf(core.T().AfkSetConfirm, core.T().AFKEnabled, msg))
			default:
				ctx.Reply(core.MenuHeader("afk") + core.T().AfkUsage)
			}
			return nil
		},
	})
}
