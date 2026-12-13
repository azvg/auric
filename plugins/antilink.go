package plugins

import (
	"fmt"
	"regexp"
	"strings"
)

var urlRegex = regexp.MustCompile(`(?i)https?://[^\s]+|www\.[^\s]+`)

func init() {
	Register(&Command{
		Pattern:  "antilink",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			args := ctx.Args

			if len(args) == 0 {
				mode := GetAntilinkMode(chatJID)
				ctx.Reply(MenuHeader("antilink") + fmt.Sprintf(T().AntilinkStatus, mode))
				return nil
			}

			switch strings.ToLower(args[0]) {
			case "on":
				SetAntilinkMode(chatJID, "delete")
				ctx.Reply(T().AntilinkOn)
			case "off":
				SetAntilinkMode(chatJID, "off")
				ctx.Reply(T().AntilinkOff)
			case "set":
				if len(args) < 2 {
					ctx.Reply(T().AntilinkSetUsage)
					return nil
				}
				switch strings.ToLower(args[1]) {
				case "kick":
					SetAntilinkMode(chatJID, "kick")
					ctx.Reply(fmt.Sprintf(T().AntilinkSet, "kick"))
				case "null":
					SetAntilinkMode(chatJID, "null")
					ctx.Reply(T().AntilinkNullMode)
				default:
					ctx.Reply(T().AntilinkUnknownAct)
				}
			default:
				ctx.Reply(T().AntilinkUsage)
			}
			return nil
		},
	})
}
