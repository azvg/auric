package plugins

import (
	"fmt"
	"strings"
)

func init() {
	Register(&Command{
		Pattern:  "afk",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			args := ctx.Args
			if len(args) == 0 {
				ctx.Reply(MenuHeader("afk") + T().AfkUsage)
				return nil
			}
			sub := strings.ToLower(args[0])

			userKey := OwnerPhone
			if userKey == "" {
				userKey = ctx.Event.Info.Sender.User
			}
			switch sub {
			case "on":
				existing := GetAFK(userKey)
				msg := ""
				if existing != nil {
					msg = existing.Message
				}
				SetAFK(userKey, msg)
				ctx.Reply(T().AFKEnabled)
			case "off":
				if GetAFK(userKey) == nil {
					ctx.Reply(T().AFKNotActive)
					return nil
				}
				ClearAFK(userKey)
				ctx.Reply(T().AFKOff)
			case "set":
				msg := strings.TrimSpace(strings.TrimPrefix(ctx.Text, args[0]))
				if msg == "" {
					ctx.Reply(T().AFKSetUsage)
					return nil
				}
				SetAFK(userKey, msg)
				ctx.Reply(fmt.Sprintf(T().AfkSetConfirm, T().AFKEnabled, msg))
			default:
				ctx.Reply(MenuHeader("afk") + T().AfkUsage)
			}
			return nil
		},
	})
}
