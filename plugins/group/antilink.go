package group

import (
	"auric/plugins/core"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "antilink",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			args := ctx.Args

			if len(args) == 0 {
				mode := core.GetAntilinkMode(chatJID)
				ctx.Reply(core.MenuHeader("antilink") + fmt.Sprintf(core.T().AntilinkStatus, mode))
				return nil
			}

			switch strings.ToLower(args[0]) {
			case "on":
				core.SetAntilinkMode(chatJID, "delete")
				ctx.Reply(core.T().AntilinkOn)
			case "off":
				core.SetAntilinkMode(chatJID, "off")
				ctx.Reply(core.T().AntilinkOff)
			case "set":
				if len(args) < 2 {
					ctx.Reply(core.T().AntilinkSetUsage)
					return nil
				}
				switch strings.ToLower(args[1]) {
				case "kick":
					core.SetAntilinkMode(chatJID, "kick")
					ctx.Reply(fmt.Sprintf(core.T().AntilinkSet, "kick"))
				case "null":
					core.SetAntilinkMode(chatJID, "null")
					ctx.Reply(core.T().AntilinkNullMode)
				default:
					ctx.Reply(core.T().AntilinkUnknownAct)
				}
			default:
				ctx.Reply(core.T().AntilinkUsage)
			}
			return nil
		},
	})
}
