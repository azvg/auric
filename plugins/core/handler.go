package core

import (
	"context"
	"fmt"
	"os"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var MetaJID = types.NewMetaAIJID

type MessageHook func(client *whatsmeow.Client, evt *events.Message)

type GroupInfoHook func(client *whatsmeow.Client, evt *events.GroupInfo)

type UndecryptableHook func(client *whatsmeow.Client, evt *events.UndecryptableMessage)

type CallHook func(client *whatsmeow.Client, evt *events.CallOffer)

var (
	messageHooks       []MessageHook
	statusHooks        []MessageHook
	metaHooks          []MessageHook
	modHooks           []MessageHook
	groupInfoHooks     []GroupInfoHook
	undecryptableHooks []UndecryptableHook
	callHooks          []CallHook
)

func RegisterMessageHook(fn MessageHook) {
	messageHooks = append(messageHooks, fn)
}

func RegisterStatusHook(fn MessageHook) {
	statusHooks = append(statusHooks, fn)
}

func RegisterMetaHook(fn MessageHook) {
	metaHooks = append(metaHooks, fn)
}

func RegisterModerationHook(fn MessageHook) {
	modHooks = append(modHooks, fn)
}

func RegisterGroupInfoHook(fn GroupInfoHook) {
	groupInfoHooks = append(groupInfoHooks, fn)
}

func RegisterUndecryptableHook(fn UndecryptableHook) {
	undecryptableHooks = append(undecryptableHooks, fn)
}

func RegisterCallHook(fn CallHook) {
	callHooks = append(callHooks, fn)
}

func SafeGo(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "[handler] recovered panic: %v\n", r)
			}
		}()
		fn()
	}()
}

func ExtractMsgText(evt *events.Message) string {
	return ExtractText(evt)
}

func MetaDebug(client *whatsmeow.Client, text string) {
	target := types.JID{}
	if OwnerPhone != "" {
		target = types.NewJID(OwnerPhone, types.DefaultUserServer)
	} else if client.Store.ID != nil {
		target = client.Store.ID.ToNonAD()
	}
	if target.IsEmpty() {
		return
	}
	client.SendMessage(context.Background(), target, &waProto.Message{
		Conversation: proto.String("Meta debug: " + text),
	})
}

func runMessageHooks(hooks []MessageHook, client *whatsmeow.Client, v *events.Message) {
	for _, hook := range hooks {
		h := hook
		SafeGo(func() { h(client, v) })
	}
}

func NewHandler(client *whatsmeow.Client) func(evt any) {
	return func(evt any) {
		switch v := evt.(type) {
		case *events.CallOffer:
			for _, hook := range callHooks {
				h := hook
				SafeGo(func() { h(client, v) })
			}
		case *events.GroupInfo:
			for _, hook := range groupInfoHooks {
				h := hook
				SafeGo(func() { h(client, v) })
			}
		case *events.UndecryptableMessage:
			if v.Info.Chat.Server == types.BotServer || v.Info.Sender.Server == types.BotServer {
				SafeGo(func() {
					MetaDebug(client, "undecryptable chat="+v.Info.Chat.String()+" sender="+v.Info.Sender.String()+" type="+string(v.UnavailableType))
				})
			}
			for _, hook := range undecryptableHooks {
				h := hook
				SafeGo(func() { h(client, v) })
			}
		case *events.Message:
			SafeGo(func() { SaveUser(v) })
			SafeGo(func() { StoreViewOnceMedia(v) })
			SafeGo(func() { SaveIncomingVV(v) })
			runMessageHooks(messageHooks, client, v)
			if v.Info.Chat == types.StatusBroadcastJID {
				runMessageHooks(statusHooks, client, v)
				return
			}
			if v.Info.Chat.Server == types.BotServer || v.Info.Sender.Server == types.BotServer || v.Info.Sender.User == MetaJID.User || v.Info.Sender.User == types.MetaAIJID.User {
				SafeGo(func() {
					MetaDebug(client, fmt.Sprintf("incoming chat=%s sender=%s fromMe=%v conv=%v ext=%v rich=%v img=%v proto=%v resID=%q",
						v.Info.Chat, v.Info.Sender, v.Info.IsFromMe,
						v.Message.GetConversation() != "",
						v.Message.GetExtendedTextMessage() != nil,
						v.Message.GetRichResponseMessage() != nil,
						v.Message.GetImageMessage() != nil,
						v.Message.GetProtocolMessage() != nil,
						v.Message.GetMessageContextInfo().GetBotMetadata().GetBotResponseID()))
				})
				runMessageHooks(metaHooks, client, v)
				return
			}
			runMessageHooks(modHooks, client, v)
			SafeGo(func() { Dispatch(client, v) })
		}
	}
}
