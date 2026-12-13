package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "warn",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			arg := ""
			reason := ""
			if len(ctx.Args) > 0 {
				arg = ctx.Args[0]
				if len(ctx.Args) > 1 {
					reason = " " + strings.Join(ctx.Args[1:], " ")
				}
			}
			phone, lid := core.ResolveTarget(ctx, arg)
			if phone == "" && lid == "" {
				if arg == "" {
					ctx.Reply(core.T().WarnUsage)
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

			chatJID := ctx.Event.Info.Chat.String()
			userID := p.JID.User
			count := core.AddWarn(chatJID, userID)

			reasonStr := ""
			if reason != "" {
				reasonStr = "\nReason:" + reason
			}
			senderJIDStr := p.JID.ToNonAD().String()
			warnMsg := fmt.Sprintf(core.T().WarnText, userID, reasonStr, count)
			core.SendMention(ctx, warnMsg, []string{senderJIDStr})

			if count >= 3 {
				ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
					[]types.JID{p.JID.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
				ctx.Reply(core.T().WarnKicked)
				core.ResetWarns(chatJID, userID)
			}
			return nil
		},
	})
}
