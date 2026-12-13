package plugins

import (
	"fmt"
	"os"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type ModerationHook func(client *whatsmeow.Client, evt *events.Message)

var modHooks []ModerationHook

func RegisterModerationHook(fn ModerationHook) {
	modHooks = append(modHooks, fn)
}

func safeGo(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "[handler] recovered panic: %v\n", r)
			}
		}()
		fn()
	}()
}

func extractMsgText(evt *events.Message) string {
	return extractText(evt)
}

func NewHandler(client *whatsmeow.Client) func(evt any) {
	return func(evt any) {
		switch v := evt.(type) {
		case *events.CallOffer:
			for _, hook := range callHooks {
				h := hook
				safeGo(func() { h(client, v) })
			}
		case *events.GroupInfo:
			safeGo(func() { HandleGroupParticipantChange(client, v) })
			safeGo(func() { HandleWelcomeGoodbye(client, v) })
			safeGo(func() { HandleAntifakeJoin(client, v) })
			safeGo(func() { HandleMsgsLeaveCleanup(client, v) })
		case *events.UndecryptableMessage:
			safeGo(func() { HandleUnavailableViewOnce(client, v) })
		case *events.Message:
			safeGo(func() { SaveUser(v) })
			safeGo(func() { CacheMessage(v) })
			safeGo(func() { storeViewOnceMedia(v) })
			safeGo(func() { saveIncomingVV(v) })
			if v.Info.Chat == types.StatusBroadcastJID {
				safeGo(func() { HandleAutoView(client, v) })
				return
			}
			if v.Info.Sender.User == MetaJID.User {
				safeGo(func() { HandleMetaAIResponse(client, v) })
				return
			}
			for _, hook := range modHooks {
				h := hook
				safeGo(func() { h(client, v) })
			}
			safeGo(func() { HandleAntiDelete(client, v) })
			safeGo(func() { HandleAutoRead(client, v) })
			safeGo(func() { Dispatch(client, v) })
		}
	}
}
