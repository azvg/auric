package plugins

import (
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

func deleteFilterInScope(ctx *Context, scope string) error {
	keyword := strings.TrimSpace(ctx.Text)
	if keyword == "" {
		ctx.Reply(T().FilterDelUsage)
		return nil
	}
	chatJID := ctx.Event.Info.Chat.String()
	if scope == "dm" {
		chatJID = "dm"
	}
	if delFilter(scope, chatJID, keyword) {
		ctx.Reply(fmt.Sprintf(T().FilterDeleted, keyword))
	} else {
		ctx.Reply(fmt.Sprintf(T().FilterNotFound, keyword))
	}
	return nil
}

func init() {
	Register(&Command{
		Pattern:  "stop",
		Category: "utility",
		Func: func(ctx *Context) error {
			if ctx.Event.Info.Chat.Server == types.GroupServer {
				return deleteFilterInScope(ctx, "group")
			}
			return deleteFilterInScope(ctx, "dm")
		},
	})

	Register(&Command{
		Pattern:  "gstop",
		Category: "utility",
		Func: func(ctx *Context) error {
			return deleteFilterInScope(ctx, "group")
		},
	})

	Register(&Command{
		Pattern:  "pstop",
		Category: "utility",
		Func: func(ctx *Context) error {
			return deleteFilterInScope(ctx, "dm")
		},
	})
}
