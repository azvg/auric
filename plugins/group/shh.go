package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "shh",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			args := ctx.Args

			if len(args) == 0 {
				ctx.Reply(core.MenuHeader("shh") + core.T().ShhUsage)
				return nil
			}

			if strings.ToLower(args[0]) == "off" {
				arg := ""
				if len(args) > 1 {
					arg = args[1]
				}
				phone, lid := core.ResolveTarget(ctx, arg)
				if phone == "" && lid == "" {
					if arg == "" {
						ctx.Reply(core.T().ShhOffUsage)
					} else {
						ctx.Reply(core.T().UserResolveFail)
					}
					return nil
				}

				group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
					return nil
				}
				p := core.FindParticipant(group.Participants, phone, lid)
				if p == nil {
					ctx.Reply(core.T().UserNotFound)
					return nil
				}
				userID := p.JID.User
				if !core.IsShhed(chatJID, userID) {
					ctx.Reply(core.T().ShhNotShhed)
					return nil
				}
				core.SetUnShh(chatJID, userID)
				senderJIDStr := p.JID.ToNonAD().String()
				core.SendMention(ctx, fmt.Sprintf(core.T().ShhOffOK, "@"+userID), []string{senderJIDStr})
				return nil
			}

			arg0 := ""
			if len(args) > 0 {
				arg0 = args[0]
			}
			phone, lid := core.ResolveTarget(ctx, arg0)
			if phone == "" && lid == "" {
				if arg0 == "" {
					ctx.Reply(core.T().ShhUsage)
				} else {
					ctx.Reply(core.T().UserResolveFail)
				}
				return nil
			}

			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			p := core.FindParticipant(group.Participants, phone, lid)
			if p == nil {
				ctx.Reply(core.T().UserNotFound)
				return nil
			}
			userID := p.JID.User
			if core.IsShhed(chatJID, userID) {
				ctx.Reply(core.T().ShhAlready)
				return nil
			}
			core.SetShh(chatJID, userID)
			senderJIDStr := p.JID.ToNonAD().String()
			core.SendMention(ctx, fmt.Sprintf(core.T().ShhOK, "@"+userID), []string{senderJIDStr})
			return nil
		},
	})
}
