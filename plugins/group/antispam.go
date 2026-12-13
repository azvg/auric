package group

import (
	"auric/plugins/core"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "antispam",
		IsGroup:  false,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			args := ctx.Args

			if len(args) == 0 {
				mode := core.GetAntispamMode(chatJID)
				ctx.Reply(core.MenuHeader("antispam") + fmt.Sprintf(core.T().AntispamStatus, mode))
				return nil
			}

			switch strings.ToLower(args[0]) {
			case "on":
				core.SetAntispamMode(chatJID, "on")
				ctx.Reply(core.T().AntispamOn)
			case "off":
				core.SetAntispamMode(chatJID, "off")
				ctx.Reply(core.T().AntispamOff)
			case "allow":
				arg := ""
				if len(args) > 1 {
					arg = args[1]
				}
				phone, lid := core.ResolveTarget(ctx, arg)
				if phone == "" && lid == "" {
					ctx.Reply(core.T().UserResolveFail)
					return nil
				}
				userID := phone
				if userID == "" {
					userID = lid
				}
				core.SetAntispamWhitelist(chatJID, userID, true)
				ctx.Reply(core.T().AntispamAllowed)
			default:
				ctx.Reply(core.T().AntispamUsage)
			}
			return nil
		},
	})
}
