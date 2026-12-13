package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type editRecord struct {
	versions   []string
	count      int
	chat       string
	sender     string
	recordedAt time.Time
}

var editStore = struct {
	sync.Mutex
	m     map[string]*editRecord
	order []string
}{m: make(map[string]*editRecord)}

const editStoreMax = 2000

func protoText(m *waProto.Message) string {
	if m == nil {
		return ""
	}
	if t := m.GetConversation(); t != "" {
		return t
	}
	if t := m.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	if t := m.GetImageMessage().GetCaption(); t != "" {
		return t
	}
	if t := m.GetVideoMessage().GetCaption(); t != "" {
		return t
	}
	return ""
}

func recordEditOriginal(id, chat, sender, text string) {
	if id == "" || text == "" {
		return
	}
	editStore.Lock()
	defer editStore.Unlock()
	if _, exists := editStore.m[id]; exists {
		return
	}
	editStore.m[id] = &editRecord{
		versions:   []string{text},
		chat:       chat,
		sender:     sender,
		recordedAt: time.Now(),
	}
	editStore.order = append(editStore.order, id)
	for len(editStore.m) > editStoreMax {
		oldest := editStore.order[0]
		editStore.order = editStore.order[1:]
		delete(editStore.m, oldest)
	}
}

func parseAntiEditConfig(raw string) (dest, scope string, ok bool) {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(parts) == 0 || len(parts) > 2 {
		return "", "", false
	}
	dest = parts[0]
	if len(parts) > 1 {
		scope = parts[1]
	}
	switch scope {
	case "", "pm", "gm", "no-pm", "no-gm":
	default:
		return "", "", false
	}
	switch dest {
	case "p", "g", "off", "false":
		return dest, scope, true
	}
	if strings.Contains(dest, "@") {
		if _, err := types.ParseJID(dest); err == nil {
			return dest, scope, true
		}
	}
	return "", "", false
}

func checkAntiEditScope(scope, chatJID string) bool {
	if scope == "" {
		return true
	}
	isGroup := strings.HasSuffix(chatJID, "@g.us")
	switch scope {
	case "pm", "no-gm":
		return !isGroup
	case "gm", "no-pm":
		return isGroup
	}
	return true
}

func resolveAntiEditDest(client *whatsmeow.Client, dest, chatJID string) (types.JID, bool) {
	switch dest {
	case "g":
		jid, err := types.ParseJID(chatJID)
		if err != nil {
			return types.JID{}, false
		}
		return jid, true
	case "p", "on":
		if core.OwnerPhone != "" {
			return types.NewJID(core.OwnerPhone, types.DefaultUserServer), true
		}
		if client.Store != nil && client.Store.ID != nil {
			return client.Store.ID.ToNonAD(), true
		}
		return types.JID{}, false
	default:
		jid, err := types.ParseJID(dest)
		if err != nil {
			return types.JID{}, false
		}
		return jid, true
	}
}

func handleAntiEditHook(client *whatsmeow.Client, evt *events.Message) {
	if p := evt.Message.GetProtocolMessage(); p != nil {
		if p.GetType() == waProto.ProtocolMessage_MESSAGE_EDIT {
			handleMessageEdit(client, evt, p)
		}
		return
	}
	if text := protoText(evt.Message); text != "" {
		recordEditOriginal(string(evt.Info.ID), evt.Info.Chat.String(), evt.Info.Sender.String(), text)
	}
}

func handleMessageEdit(client *whatsmeow.Client, evt *events.Message, p *waProto.ProtocolMessage) {
	dest := core.BotSettings.GetAntiEditDest()
	if dest == "" {
		return
	}
	key := p.GetKey()
	origID := key.GetID()
	if origID == "" {
		return
	}
	chatJID := evt.Info.Chat.String()
	if !checkAntiEditScope(core.BotSettings.GetAntiEditScope(), chatJID) {
		return
	}
	newText := protoText(p.GetEditedMessage())
	editStore.Lock()
	rec, ok := editStore.m[origID]
	if !ok {
		msgCache.RLock()
		cached, cachedOK := msgCache.m[origID]
		msgCache.RUnlock()
		if cachedOK {
			if origText := protoText(cached.msg.Message); origText != "" {
				rec = &editRecord{
					versions:   []string{origText},
					chat:       cached.msg.Info.Chat.String(),
					sender:     cached.msg.Info.Sender.String(),
					recordedAt: time.Now(),
				}
				editStore.m[origID] = rec
				editStore.order = append(editStore.order, origID)
				ok = true
			}
		}
	}
	if !ok || rec == nil {
		editStore.Unlock()
		return
	}
	if time.Since(rec.recordedAt) > 10*time.Minute {
		delete(editStore.m, origID)
		editStore.Unlock()
		return
	}
	if newText != "" {
		rec.versions = append(rec.versions, newText)
	}
	rec.count++
	count := rec.count
	versions := append([]string(nil), rec.versions...)
	sender := rec.sender
	editStore.Unlock()

	targetJID, ok := resolveAntiEditDest(client, dest, chatJID)
	if !ok {
		return
	}
	senderUser := sender
	if idx := strings.Index(sender, "@"); idx != -1 {
		senderUser = sender[:idx]
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(core.T().AntieditEdited, count))
	sb.WriteString("\n@")
	sb.WriteString(senderUser)
	for i := len(versions) - 1; i >= 0; i-- {
		fmt.Fprintf(&sb, "\n\n*#%d*\n%s", i+1, versions[i])
	}
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(sb.String()),
			ContextInfo: &waProto.ContextInfo{
				MentionedJID: []string{sender},
			},
		},
	}
	msgCache.RLock()
	cached, cachedOK := msgCache.m[origID]
	msgCache.RUnlock()
	if cachedOK {
		msg.GetExtendedTextMessage().ContextInfo.StanzaID = proto.String(cached.msg.Info.ID)
		msg.GetExtendedTextMessage().ContextInfo.Participant = proto.String(cached.msg.Info.Sender.String())
		msg.GetExtendedTextMessage().ContextInfo.RemoteJID = proto.String(cached.msg.Info.Chat.String())
		msg.GetExtendedTextMessage().ContextInfo.QuotedMessage = cached.msg.Message
	}
	id := client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{Client: client, To: targetJID, Msg: msg, ID: id})
}

func init() {
	core.RegisterModerationHook(handleAntiEditHook)

	core.Register(&core.Command{
		Pattern:  "antiedit",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			raw := strings.TrimSpace(ctx.Text)
			if raw == "" {
				ctx.Reply(core.MenuHeader("antiedit") + core.T().AntieditUsage)
				return nil
			}
			dest, scope, ok := parseAntiEditConfig(raw)
			if !ok {
				ctx.Reply(core.MenuHeader("antiedit") + core.T().AntieditUsage)
				return nil
			}
			if strings.Contains(dest, "@") {
				jid, _ := types.ParseJID(dest)
				if jid.Server == types.GroupServer {
					if _, err := ctx.Client.GetGroupInfo(context.Background(), jid); err != nil {
						ctx.Reply(core.T().AntieditInvalidJID)
						return nil
					}
				} else {
					resp, err := ctx.Client.IsOnWhatsApp(context.Background(), []string{jid.User})
					if err != nil || len(resp) == 0 || !resp[0].IsIn {
						ctx.Reply(core.T().AntieditInvalidJID)
						return nil
					}
				}
			}
			if dest == "off" || dest == "false" {
				core.BotSettings.SetAntiEdit("", "")
				core.SaveSettings()
				ctx.Reply(core.T().AntieditDisabled)
				return nil
			}
			core.BotSettings.SetAntiEdit(dest, scope)
			core.SaveSettings()
			var reply string
			switch dest {
			case "p":
				reply = core.T().AntieditDestSudo
			case "g":
				reply = core.T().AntieditDestChat
			default:
				reply = fmt.Sprintf(core.T().AntieditDestJID, dest)
			}
			switch scope {
			case "pm":
				reply += "\n" + core.T().AntieditScopePM
			case "gm":
				reply += "\n" + core.T().AntieditScopeGM
			case "no-pm":
				reply += "\n" + core.T().AntieditScopeNoPM
			case "no-gm":
				reply += "\n" + core.T().AntieditScopeNoGM
			}
			ctx.Reply(reply)
			return nil
		},
	})
}
