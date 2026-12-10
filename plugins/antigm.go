package plugins

import (
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func handleAntigmHook(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.Chat.Server != types.GroupServer {
		return
	}
	chatJID := evt.Info.Chat.String()
	cfg := getAntigm(chatJID)
	if !cfg.enabled {
		return
	}
	if getAntistatusEnabled(chatJID) {
		return
	}
	if !isGroupStatusMsg(evt) {
		return
	}
	if evt.Info.IsFromMe {
		return
	}
	if client.Store == nil || client.Store.ID == nil {
		return
	}
	group, err := getCachedGroupInfo(client, evt.Info.Chat)
	if err != nil {
		return
	}
	botUser := client.Store.ID.User
	if !botIsAdmin(group.Participants, ownerPhone, botUser) {
		return
	}
	sender := evt.Info.Sender
	if p := findParticipant(group.Participants, sender.User, evt.Info.SenderAlt.User); p != nil && (p.IsAdmin || p.IsSuperAdmin) {
		return
	}
	for _, ignored := range strings.Split(cfg.filter, ",") {
		ignored = strings.TrimSpace(ignored)
		if ignored != "" && (ignored == chatJID || ignored == sender.String() || ignored == sender.ToNonAD().String()) {
			return
		}
	}
	revokeMsg(client, evt.Info.Chat, sender, string(evt.Info.ID))
	senderJIDStr := sender.ToNonAD().String()
	switch cfg.action {
	case "kick":
		client.UpdateGroupParticipants(context.Background(), evt.Info.Chat,
			[]types.JID{sender.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
		notify := fmt.Sprintf(T().AntigmKicked, sender.User)
		sendMentionToChat(client, evt.Info.Chat, notify, []string{senderJIDStr})
	case "warn":
		count := addWarn(chatJID, sender.User)
		reason := "\nReason: " + T().AntigmWarnReason
		warnMsg := fmt.Sprintf(T().WarnText, sender.User, reason, count)
		sendMentionToChat(client, evt.Info.Chat, warnMsg, []string{senderJIDStr})
		if count >= 3 {
			client.UpdateGroupParticipants(context.Background(), evt.Info.Chat,
				[]types.JID{sender.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
			sendMentionToChat(client, evt.Info.Chat, T().WarnKicked, []string{senderJIDStr})
			resetWarns(chatJID, sender.User)
		}
	}
}

func init() {
	RegisterModerationHook(handleAntigmHook)

	Register(&Command{
		Pattern:  "antigm",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			cfg := getAntigm(chatJID)
			match := strings.TrimSpace(ctx.Text)
			if match == "" {
				ctx.Reply(T().AntigmUsage)
				return nil
			}
			parts := strings.Fields(match)
			cmd := strings.ToLower(parts[0])
			args := strings.TrimSpace(match[len(parts[0]):])
			switch cmd {
			case "on", "off":
				cfg.enabled = cmd == "on"
				setAntigm(chatJID, cfg)
				if cfg.enabled {
					ctx.Reply(T().AntigmEnabled)
				} else {
					ctx.Reply(T().AntigmDisabled)
				}
				return nil
			case "delete", "warn", "kick":
				cfg.action = cmd
				setAntigm(chatJID, cfg)
				ctx.Reply(fmt.Sprintf(T().AntigmAction, cmd))
				return nil
			case "ignore":
				if args == "" {
					ctx.Reply(T().AntigmIgnorePrompt)
					return nil
				}
				seen := map[string]bool{}
				var merged []string
				for _, j := range strings.Split(cfg.filter, ",") {
					j = strings.TrimSpace(j)
					if j != "" && !seen[j] {
						seen[j] = true
						merged = append(merged, j)
					}
				}
				for _, j := range strings.Split(args, ",") {
					j = strings.TrimSpace(j)
					if j != "" && !seen[j] {
						seen[j] = true
						merged = append(merged, j)
					}
				}
				cfg.filter = strings.Join(merged, ",")
				setAntigm(chatJID, cfg)
				ctx.Reply(T().AntigmFilter)
				return nil
			default:
				ctx.Reply(T().AntigmUsage)
				return nil
			}
		},
	})
}
