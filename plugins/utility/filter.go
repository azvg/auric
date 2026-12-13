package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.RegisterModerationHook(filterHook)

	core.Register(&core.Command{
		Pattern:  "filter",
		Category: "utility",
		Func:     filterListCmd,
	})

	core.Register(&core.Command{
		Pattern:  "gfilter",
		Category: "utility",
		Func:     gfilterCmd,
	})

	core.Register(&core.Command{
		Pattern:  "dfilter",
		Category: "utility",
		Func:     dfilterCmd,
	})
}

func filterHook(client *whatsmeow.Client, evt *events.Message) {
	text := core.ExtractMsgText(evt)
	if text == "" {
		return
	}
	isGroup := evt.Info.Chat.Server == types.GroupServer
	chatJID := evt.Info.Chat.String()

	var response string
	var found bool

	if isGroup {
		response, found = core.MatchFilter("group", chatJID, text)
	} else {
		response, found = core.MatchFilter("dm", "dm", text)
	}

	if found {
		client.SendMessage(context.Background(), evt.Info.Chat,
			&waProto.Message{Conversation: proto.String(response)})
	}
}

func filterListCmd(ctx *core.Context) error {
	isGroup := ctx.Event.Info.Chat.Server == types.GroupServer
	var filters map[string]string
	if isGroup {
		filters = core.GetFilters("group", ctx.Event.Info.Chat.String())
	} else {
		filters = core.GetFilters("dm", "dm")
	}
	if len(filters) == 0 {
		ctx.Reply(core.T().FilterNone)
		return nil
	}
	var sb strings.Builder
	for k, v := range filters {
		sb.WriteString(fmt.Sprintf("*%s* → %s\n", k, v))
	}
	ctx.Reply(fmt.Sprintf(core.T().FilterList, strings.TrimRight(sb.String(), "\n")))
	return nil
}

func gfilterCmd(ctx *core.Context) error {
	return handleFilterCmd(ctx, "group", ctx.Event.Info.Chat.String())
}

func dfilterCmd(ctx *core.Context) error {
	return handleFilterCmd(ctx, "dm", "dm")
}

func handleFilterCmd(ctx *core.Context, scope, chatJID string) error {
	if len(ctx.Args) == 0 {
		filters := core.GetFilters(scope, chatJID)
		if len(filters) == 0 {
			ctx.Reply(core.T().FilterNone)
			return nil
		}
		var sb strings.Builder
		for k, v := range filters {
			sb.WriteString(fmt.Sprintf("*%s* → %s\n", k, v))
		}
		ctx.Reply(fmt.Sprintf(core.T().FilterList, strings.TrimRight(sb.String(), "\n")))
		return nil
	}

	sub := strings.ToLower(ctx.Args[0])
	rest := strings.TrimSpace(strings.TrimPrefix(ctx.Text, ctx.Args[0]))

	switch sub {
	case "set":
		idx := strings.IndexByte(rest, '|')
		if idx < 0 || strings.TrimSpace(rest[:idx]) == "" {
			ctx.Reply(core.T().FilterSetUsage)
			return nil
		}
		keyword := strings.TrimSpace(rest[:idx])
		response := strings.TrimSpace(rest[idx+1:])
		if response == "" {
			ctx.Reply(core.T().FilterSetUsage)
			return nil
		}
		core.SetFilter(scope, chatJID, keyword, response)
		ctx.Reply(fmt.Sprintf(core.T().FilterSet, keyword))

	case "del":
		keyword := strings.TrimSpace(rest)
		if keyword == "" {
			ctx.Reply(core.T().FilterDelUsage)
			return nil
		}
		if core.DelFilter(scope, chatJID, keyword) {
			ctx.Reply(fmt.Sprintf(core.T().FilterDeleted, keyword))
		} else {
			ctx.Reply(fmt.Sprintf(core.T().FilterNotFound, keyword))
		}

	case "get":
		keyword := strings.TrimSpace(rest)
		filters := core.GetFilters(scope, chatJID)
		if resp, ok := filters[keyword]; ok {
			ctx.Reply(fmt.Sprintf(core.T().FilterResponse, keyword, resp))
		} else {
			ctx.Reply(fmt.Sprintf(core.T().FilterNotFound, keyword))
		}

	default:
		ctx.Reply(core.T().FilterSetUsage)
	}
	return nil
}
