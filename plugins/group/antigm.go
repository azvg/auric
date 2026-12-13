package group

import (
	"auric/plugins/core"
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
	cfg := core.GetAntigm(chatJID)
	if !cfg.Enabled {
		return
	}
	if !core.IsGroupStatusMsg(evt) {
		return
	}
	if evt.Info.IsFromMe {
		return
	}
	if client.Store == nil || client.Store.ID == nil {
		return
	}
	group, err := core.GetCachedGroupInfo(client, evt.Info.Chat)
	if err != nil {
		return
	}
	botUser := client.Store.ID.User
	if !core.BotIsAdmin(group.Participants, core.OwnerPhone, botUser) {
		return
	}
	sender := evt.Info.Sender
	if p := core.FindParticipant(group.Participants, sender.User, evt.Info.SenderAlt.User); p != nil && (p.IsAdmin || p.IsSuperAdmin) {
		return
	}
	for _, ignored := range strings.Split(cfg.Filter, ",") {
		ignored = strings.TrimSpace(ignored)
		if ignored != "" && (ignored == chatJID || ignored == sender.String() || ignored == sender.ToNonAD().String()) {
			return
		}
	}
	core.RevokeMsg(client, evt.Info.Chat, sender, string(evt.Info.ID))
	senderJIDStr := sender.ToNonAD().String()
	switch cfg.Action {
	case "kick":
		client.UpdateGroupParticipants(context.Background(), evt.Info.Chat,
			[]types.JID{sender.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
		notify := fmt.Sprintf(core.T().AntigmKicked, sender.User)
		core.SendMentionToChat(client, evt.Info.Chat, notify, []string{senderJIDStr})
	case "warn":
		count := core.AddWarn(chatJID, sender.User)
		reason := fmt.Sprintf(core.T().AntigmReason, core.T().AntigmWarnReason)
		warnMsg := fmt.Sprintf(core.T().WarnText, sender.User, reason, count)
		core.SendMentionToChat(client, evt.Info.Chat, warnMsg, []string{senderJIDStr})
		if count >= 3 {
			client.UpdateGroupParticipants(context.Background(), evt.Info.Chat,
				[]types.JID{sender.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
			core.SendMentionToChat(client, evt.Info.Chat, core.T().WarnKicked, []string{senderJIDStr})
			core.ResetWarns(chatJID, sender.User)
		}
	}
}

func init() {
	core.RegisterModerationHook(handleAntigmHook)

	core.Register(&core.Command{
		Pattern:  "antigm",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			cfg := core.GetAntigm(chatJID)
			match := strings.TrimSpace(ctx.Text)
			if match == "" {
				ctx.Reply(core.T().AntigmUsage)
				return nil
			}
			parts := strings.Fields(match)
			cmd := strings.ToLower(parts[0])
			args := strings.TrimSpace(match[len(parts[0]):])
			switch cmd {
			case "on", "off":
				cfg.Enabled = cmd == "on"
				core.SetAntigm(chatJID, cfg)
				if cfg.Enabled {
					ctx.Reply(core.T().AntigmEnabled)
				} else {
					ctx.Reply(core.T().AntigmDisabled)
				}
				return nil
			case "delete", "warn", "kick":
				cfg.Action = cmd
				core.SetAntigm(chatJID, cfg)
				ctx.Reply(fmt.Sprintf(core.T().AntigmAction, cmd))
				return nil
			case "ignore":
				if args == "" {
					ctx.Reply(core.T().AntigmIgnorePrompt)
					return nil
				}
				seen := map[string]bool{}
				var merged []string
				for _, j := range strings.Split(cfg.Filter, ",") {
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
				cfg.Filter = strings.Join(merged, ",")
				core.SetAntigm(chatJID, cfg)
				ctx.Reply(core.T().AntigmFilter)
				return nil
			default:
				ctx.Reply(core.T().AntigmUsage)
				return nil
			}
		},
	})
}
