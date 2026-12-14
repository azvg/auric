package ai

import (
	"auric/plugins/core"
	"context"
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waAICommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var metaMu sync.Mutex

const (
	metaPendingTTL  = 10 * time.Minute
	metaPendingMax  = 100
	metaResponseMax = 200
)

type metaPending struct {
	chat types.JID
	at   time.Time
}

var (
	pendingReplies = make(map[string]metaPending)
	pendingOrder   []string
)

var (
	sentMessageIDs        = make(map[string]types.MessageID)
	lastProcessedResponse = make(map[string]string)
	responseOrder         []string
)

func pruneMetaPending(now time.Time) {
	for len(pendingOrder) > 0 {
		id := pendingOrder[0]
		p, ok := pendingReplies[id]
		if ok && now.Sub(p.at) < metaPendingTTL && len(pendingOrder) <= metaPendingMax {
			break
		}
		delete(pendingReplies, id)
		pendingOrder = pendingOrder[1:]
	}
}

func rememberMetaRequest(msgID types.MessageID, chat types.JID) {
	metaMu.Lock()
	defer metaMu.Unlock()
	pruneMetaPending(time.Now())
	if _, ok := pendingReplies[msgID]; !ok {
		pendingOrder = append(pendingOrder, msgID)
	}
	pendingReplies[msgID] = metaPending{chat: chat, at: time.Now()}
}

func rememberMetaResponse(resID string, msgID types.MessageID, text string) {
	if _, ok := sentMessageIDs[resID]; !ok {
		responseOrder = append(responseOrder, resID)
	}
	sentMessageIDs[resID] = msgID
	lastProcessedResponse[resID] = text
	for len(responseOrder) > metaResponseMax {
		old := responseOrder[0]
		responseOrder = responseOrder[1:]
		delete(sentMessageIDs, old)
		delete(lastProcessedResponse, old)
	}
}

func metaQuotedStanza(v *events.Message) string {
	if m := v.Message.GetRichResponseMessage(); m != nil {
		return m.GetContextInfo().GetStanzaID()
	}
	if m := v.Message.GetExtendedTextMessage(); m != nil {
		return m.GetContextInfo().GetStanzaID()
	}
	if m := v.Message.GetImageMessage(); m != nil {
		return m.GetContextInfo().GetStanzaID()
	}
	if m := v.Message.GetVideoMessage(); m != nil {
		return m.GetContextInfo().GetStanzaID()
	}
	if pm := v.Message.GetProtocolMessage(); pm != nil &&
		pm.GetType() == waProto.ProtocolMessage_MESSAGE_EDIT {
		if edit := pm.GetEditedMessage(); edit != nil {
			if m := edit.GetExtendedTextMessage(); m != nil {
				return m.GetContextInfo().GetStanzaID()
			}
			if m := edit.GetImageMessage(); m != nil {
				return m.GetContextInfo().GetStanzaID()
			}
		}
	}
	return ""
}

func resolveMetaTarget(quotedStanzaID string) (types.JID, bool) {
	metaMu.Lock()
	defer metaMu.Unlock()
	return resolveMetaTargetLocked(quotedStanzaID)
}

func resolveMetaTargetLocked(quotedStanzaID string) (types.JID, bool) {
	pruneMetaPending(time.Now())
	if quotedStanzaID != "" {
		if p, ok := pendingReplies[quotedStanzaID]; ok {
			return p.chat, true
		}
	}
	if len(pendingOrder) > 0 {
		return pendingReplies[pendingOrder[len(pendingOrder)-1]].chat, true
	}
	return types.JID{}, false
}

func metaResponseText(v *events.Message) string {
	if rich := v.Message.GetRichResponseMessage(); rich != nil {
		text := ""
		for _, sub := range rich.GetSubmessages() {
			if t := sub.GetMessageText(); t != "" {
				if text != "" {
					text += "\n"
				}
				text += t
			}
		}
		if text != "" {
			return text
		}
	}
	if v.Message.Conversation != nil {
		return v.Message.GetConversation()
	}
	if v.Message.ExtendedTextMessage != nil {
		return v.Message.GetExtendedTextMessage().GetText()
	}
	if v.Message.ProtocolMessage != nil &&
		v.Message.ProtocolMessage.GetType() == waProto.ProtocolMessage_MESSAGE_EDIT {
		edit := v.Message.ProtocolMessage.EditedMessage
		if edit != nil {
			if edit.Conversation != nil {
				return edit.GetConversation()
			}
			if edit.ExtendedTextMessage != nil {
				return edit.ExtendedTextMessage.GetText()
			}
			if rich := edit.GetRichResponseMessage(); rich != nil {
				text := ""
				for _, sub := range rich.GetSubmessages() {
					if t := sub.GetMessageText(); t != "" {
						if text != "" {
							text += "\n"
						}
						text += t
					}
				}
				return text
			}
		}
	}
	return ""
}

func HandleMetaAIResponse(client *whatsmeow.Client, v *events.Message) {
	resID := v.Message.GetMessageContextInfo().GetBotMetadata().GetBotResponseID()
	if resID == "" {
		resID = v.Info.ID
	}

	if img := v.Message.GetImageMessage(); img != nil {
		targetJID, ok := resolveMetaTarget(metaQuotedStanza(v))
		if ok {
			client.SendMessage(context.Background(), targetJID, &waProto.Message{ImageMessage: img})
		}
		return
	}

	responseText := metaResponseText(v)
	subInfo := ""
	if rich := v.Message.GetRichResponseMessage(); rich != nil {
		for _, sub := range rich.GetSubmessages() {
			subInfo += fmt.Sprintf(" [type=%v textlen=%d]", sub.GetMessageType(), len(sub.GetMessageText()))
		}
	}
	core.MetaDebug(client, fmt.Sprintf("handle resID=%s textlen=%d subs=%s", resID, len(responseText), subInfo))
	if responseText == "" {
		return
	}

	metaMu.Lock()
	defer metaMu.Unlock()

	if lastText, seen := lastProcessedResponse[resID]; seen && responseText == lastText {
		return
	}

	targetJID, ok := resolveMetaTargetLocked(metaQuotedStanza(v))
	core.MetaDebug(client, fmt.Sprintf("target=%s ok=%v quoted=%s", targetJID, ok, metaQuotedStanza(v)))
	if !ok {
		return
	}

	if msgID, exists := sentMessageIDs[resID]; exists {
		editMsg := client.BuildEdit(targetJID, msgID, &waProto.Message{
			Conversation: proto.String(responseText),
		})
		if _, err := client.SendMessage(context.Background(), targetJID, editMsg); err == nil {
			lastProcessedResponse[resID] = responseText
		}
	} else {
		if resp, err := client.SendMessage(context.Background(), targetJID, &waProto.Message{
			Conversation: proto.String(responseText),
		}); err == nil {
			rememberMetaResponse(resID, resp.ID, responseText)
		}
	}
}

func init() {
	core.Register(&core.Command{
		Pattern:  "meta",
		Category: "ai",
		Func: func(ctx *core.Context) error {
			query := ctx.Text

			var outMsg *waProto.Message

			if img := ctx.Event.Message.GetImageMessage(); img != nil {
				imgCopy := proto.Clone(img).(*waProto.ImageMessage)
				imgCopy.Caption = proto.String(query)
				outMsg = &waProto.Message{ImageMessage: imgCopy}
			} else if vid := ctx.Event.Message.GetVideoMessage(); vid != nil {
				vidCopy := proto.Clone(vid).(*waProto.VideoMessage)
				vidCopy.Caption = proto.String(query)
				outMsg = &waProto.Message{VideoMessage: vidCopy}
			} else if ext := ctx.Event.Message.GetExtendedTextMessage(); ext != nil {

				quoted := ext.GetContextInfo().GetQuotedMessage()
				if quoted.GetImageMessage() != nil || quoted.GetVideoMessage() != nil {
					if query == "" {
						ctx.Reply(core.T().MetaUsage)
						return nil
					}
					extCopy := proto.Clone(ext).(*waProto.ExtendedTextMessage)
					extCopy.Text = proto.String(query)
					outMsg = &waProto.Message{ExtendedTextMessage: extCopy}
				}
			}

			if outMsg == nil {
				if query == "" {
					ctx.Reply(core.T().MetaUsage)
					return nil
				}
				outMsg = &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
					Text: proto.String(query),
				}}
			}

			bots, botErr := ctx.Client.GetBotListV2(context.Background())
			core.MetaDebug(ctx.Client, fmt.Sprintf("botlist n=%d err=%v bots=%v", len(bots), botErr, bots))

			if outMsg.MessageContextInfo == nil {
				outMsg.MessageContextInfo = &waProto.MessageContextInfo{}
			}
			secret := make([]byte, 32)
			rand.Read(secret)
			outMsg.MessageContextInfo.MessageSecret = secret
			if len(bots) > 0 {
				outMsg.MessageContextInfo.BotMetadata = &waAICommon.BotMetadata{
					PersonaID: proto.String(bots[0].PersonaID),
				}
			}

			resp, err := ctx.Client.SendMessage(context.Background(), types.MetaAIJID, outMsg)
			core.MetaDebug(ctx.Client, "sent to "+types.MetaAIJID.String()+" id="+resp.ID+" err="+fmt.Sprint(err))
			if err != nil {
				resp, err = ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, outMsg, whatsmeow.SendRequestExtra{InlineBotJID: core.MetaJID})
				core.MetaDebug(ctx.Client, "inline in "+ctx.Event.Info.Chat.String()+" id="+resp.ID+" err="+fmt.Sprint(err))
			}
			if err != nil {
				return err
			}

			rememberMetaRequest(resp.ID, ctx.Event.Info.Chat)
			return nil
		},
	})
}

func init() {
	core.RegisterMetaHook(HandleMetaAIResponse)
}
