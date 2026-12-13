package owner

import (
	"auric/plugins/core"
	"context"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "block",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := ctx.Text
			if arg == "" {
				ctx.Reply(core.T().BlockUsage)
				return nil
			}
			phone, _ := core.ResolveTarget(ctx, arg)
			if phone == "" {
				ctx.Reply(core.T().UserResolveFail)
				return nil
			}
			jid := types.NewJID(phone, types.DefaultUserServer)
			ctx.Client.UpdateBlocklist(context.Background(), jid, events.BlocklistChangeActionBlock, "")
			ctx.Reply(core.T().BlockOK)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "unblock",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := ctx.Text
			if arg == "" {
				ctx.Reply(core.T().UnblockUsage)
				return nil
			}
			phone, _ := core.ResolveTarget(ctx, arg)
			if phone == "" {
				ctx.Reply(core.T().UserResolveFail)
				return nil
			}
			jid := types.NewJID(phone, types.DefaultUserServer)
			ctx.Client.UpdateBlocklist(context.Background(), jid, events.BlocklistChangeActionUnblock, "")
			ctx.Reply(core.T().UnblockOK)
			return nil
		},
	})
}
