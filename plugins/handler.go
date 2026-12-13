package plugins

import (
	"fmt"
	"os"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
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

func runMessageHooks(hooks []MessageHook, client *whatsmeow.Client, v *events.Message) {
	for _, hook := range hooks {
		h := hook
		safeGo(func() { h(client, v) })
	}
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
			for _, hook := range groupInfoHooks {
				h := hook
				safeGo(func() { h(client, v) })
			}
		case *events.UndecryptableMessage:
			for _, hook := range undecryptableHooks {
				h := hook
				safeGo(func() { h(client, v) })
			}
		case *events.Message:
			safeGo(func() { SaveUser(v) })
			safeGo(func() { storeViewOnceMedia(v) })
			safeGo(func() { saveIncomingVV(v) })
			runMessageHooks(messageHooks, client, v)
			if v.Info.Chat == types.StatusBroadcastJID {
				runMessageHooks(statusHooks, client, v)
				return
			}
			if v.Info.Sender.User == MetaJID.User {
				runMessageHooks(metaHooks, client, v)
				return
			}
			runMessageHooks(modHooks, client, v)
			safeGo(func() { Dispatch(client, v) })
		}
	}
}
