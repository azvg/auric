package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "invite",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			code, err := ctx.Client.GetGroupInviteLink(context.Background(), ctx.Event.Info.Chat, false)
			if err != nil {
				ctx.Reply(core.T().InviteFailed)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().InviteLink, "https://chat.whatsapp.com/"+code))
			return nil
		},
	})
}
