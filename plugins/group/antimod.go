package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var (
	antiModChats   = map[string]bool{}
	pdmChats       = map[string]bool{}
	antiModChatsMu sync.RWMutex
)

func isAntiModEnabled(chatJID string) bool {
	antiModChatsMu.RLock()
	defer antiModChatsMu.RUnlock()
	return antiModChats[chatJID]
}

func setAntiModEnabled(chatJID string, on bool) {
	antiModChatsMu.Lock()
	defer antiModChatsMu.Unlock()
	if on {
		antiModChats[chatJID] = true
	} else {
		delete(antiModChats, chatJID)
	}
}

func isPdmEnabled(chatJID string) bool {
	antiModChatsMu.RLock()
	defer antiModChatsMu.RUnlock()
	return pdmChats[chatJID]
}

func setPdmEnabled(chatJID string, on bool) {
	antiModChatsMu.Lock()
	defer antiModChatsMu.Unlock()
	if on {
		pdmChats[chatJID] = true
	} else {
		delete(pdmChats, chatJID)
	}
}

func init() {
	core.Register(&core.Command{
		Pattern:  "antimod",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				setAntiModEnabled(chatJID, true)
				ctx.Reply(core.T().AntiModOn)
			case "off":
				setAntiModEnabled(chatJID, false)
				ctx.Reply(core.T().AntiModOff)
			default:
				status := "off"
				if isAntiModEnabled(chatJID) {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(core.T().AntiModStatus, status))
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "pdm",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				setPdmEnabled(chatJID, true)
				ctx.Reply(core.T().PdmOn)
			case "off":
				setPdmEnabled(chatJID, false)
				ctx.Reply(core.T().PdmOff)
			default:
				status := "off"
				if isPdmEnabled(chatJID) {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(core.T().PdmStatus, status))
			}
			return nil
		},
	})
}

func HandleGroupParticipantChange(client *whatsmeow.Client, evt *events.GroupInfo) {
	if client == nil || client.Store == nil || client.Store.ID == nil {
		return
	}
	chatJID := evt.JID.String()
	if evt.Sender == nil {
		return
	}
	botUser := client.Store.ID.User
	actor := *evt.Sender

	if actor.User == botUser {
		return
	}

	actorJIDStr := actor.ToNonAD().String()
	actorStr := actor.User

	if isPdmEnabled(chatJID) {
		for _, jid := range evt.Promote {
			msg := fmt.Sprintf(core.T().PdmPromoted, actorStr, jid.User)
			sendMentionMsg(client, evt.JID, msg, []string{actorJIDStr, jid.ToNonAD().String()})
		}
		for _, jid := range evt.Demote {
			msg := fmt.Sprintf(core.T().PdmDemoted, actorStr, jid.User)
			sendMentionMsg(client, evt.JID, msg, []string{actorJIDStr, jid.ToNonAD().String()})
		}
	}

	if !isAntiModEnabled(chatJID) {
		return
	}

	if core.BotSettings.IsSudo(actor.User) {
		return
	}

	var mentions []string
	mentions = append(mentions, actorJIDStr)

	if len(evt.Demote) > 0 {
		for _, jid := range evt.Demote {
			if jid.User == botUser {
				continue
			}
			client.UpdateGroupParticipants(context.Background(), evt.JID,
				[]types.JID{jid}, whatsmeow.ParticipantChangePromote)
			mentions = append(mentions, jid.ToNonAD().String())
		}
		client.UpdateGroupParticipants(context.Background(), evt.JID,
			[]types.JID{actor.ToNonAD()}, whatsmeow.ParticipantChangeDemote)
		msg := fmt.Sprintf(core.T().AntiModDemote, actorStr)
		sendMentionMsg(client, evt.JID, msg, mentions)
	}

	if len(evt.Promote) > 0 {
		for _, jid := range evt.Promote {
			if jid.User == botUser {
				continue
			}
			client.UpdateGroupParticipants(context.Background(), evt.JID,
				[]types.JID{jid}, whatsmeow.ParticipantChangeDemote)
			mentions = append(mentions, jid.ToNonAD().String())
		}
		client.UpdateGroupParticipants(context.Background(), evt.JID,
			[]types.JID{actor.ToNonAD()}, whatsmeow.ParticipantChangeDemote)
		msg := fmt.Sprintf(core.T().AntiModPromote, actorStr)
		sendMentionMsg(client, evt.JID, msg, mentions)
	}
}

func sendMentionMsg(client *whatsmeow.Client, chat types.JID, text string, mentions []string) {
	id := client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: client,
		To:     chat,
		Msg: &waProto.Message{
			ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text: proto.String(text),
				ContextInfo: &waProto.ContextInfo{
					MentionedJID: mentions,
				},
			},
		},
		ID: id,
	})
}

func init() {
	core.RegisterGroupInfoHook(HandleGroupParticipantChange)
}
