package group

import (
	"auric/plugins/core"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "antiword",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			args := ctx.Args

			if len(args) == 0 {
				ctx.Reply(core.MenuHeader("antiword") + core.T().AntiwordUsage)
				return nil
			}

			switch strings.ToLower(args[0]) {
			case "list":
				words := core.GetAntiwords(chatJID)
				if len(words) == 0 {
					ctx.Reply(core.T().AntiwordEmpty)
					return nil
				}
				ctx.Reply(fmt.Sprintf(core.T().AntiwordList, strings.Join(words, "\n")))
			case "add":
				if len(args) < 2 {
					ctx.Reply(core.T().AntiwordAddUsage)
					return nil
				}
				word := strings.ToLower(args[1])
				core.AddAntiword(chatJID, word)
				ctx.Reply(fmt.Sprintf(core.T().AntiwordAdded, word))
			case "remove":
				if len(args) < 2 {
					ctx.Reply(core.T().AntiwordRemoveUsage)
					return nil
				}
				word := strings.ToLower(args[1])
				core.RemoveAntiword(chatJID, word)
				ctx.Reply(fmt.Sprintf(core.T().AntiwordRemoved, word))
			default:
				ctx.Reply(core.T().AntiwordUsage)
			}
			return nil
		},
	})
}
