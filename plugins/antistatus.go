package plugins

import (
	"context"
	"fmt"
	"os"
	"strings"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func hasGroupStatusWrapper(m *waProto.Message) bool {
	return m.GetGroupStatusMessage() != nil || m.GetGroupStatusMessageV2() != nil
}

func handleAntistatusHook(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.Chat.Server != types.GroupServer || evt.Info.IsFromMe {
		return
	}
	if !hasGroupStatusWrapper(evt.Message) && !hasGroupStatusWrapper(evt.RawMessage) {
		return
	}
	if !getAntistatus(evt.Info.Chat.String()) {
		return
	}
	nodes := []waBinary.Node{{Tag: "meta", Attrs: waBinary.Attrs{"is_group_status": "true"}}}
	revoke := client.BuildRevoke(evt.Info.Chat, evt.Info.Sender, evt.Info.ID)
	if _, err := client.SendMessage(context.Background(), evt.Info.Chat, revoke, whatsmeow.SendRequestExtra{AdditionalNodes: &nodes}); err != nil {
		fmt.Fprintf(os.Stderr, "[Antistatus] delete failed: %v\n", err)
	}
}

func init() {
	RegisterModerationHook(handleAntistatusHook)

	Register(&Command{
		Pattern:  "antistatus",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			switch strings.ToLower(strings.TrimSpace(ctx.Text)) {
			case "on":
				setAntistatus(chatJID, true)
				ctx.Reply(T().AntistatusEnabled)
			case "off":
				setAntistatus(chatJID, false)
				ctx.Reply(T().AntistatusDisabled)
			default:
				state := "off"
				if getAntistatus(chatJID) {
					state = "on"
				}
				ctx.Reply(fmt.Sprintf(T().AntistatusStatus, state))
			}
			return nil
		},
	})
}
