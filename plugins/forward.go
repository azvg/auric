package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{Pattern: "forward", Category: "misc", Func: forwardCmd})
	Register(&Command{Pattern: "save", Category: "misc", Func: saveCmd})
}

func parseForwardTargets(text string) []types.JID {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t'
	})
	var targets []types.JID
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		var jid types.JID
		var err error
		if strings.Contains(f, "@") {
			jid, err = types.ParseJID(f)
		} else if isAllDigits(f) {
			server := types.DefaultUserServer
			if len(f) >= 15 && strings.HasPrefix(f, "1203") {
				server = types.GroupServer
			}
			jid, err = types.ParseJID(f + "@" + server)
		} else {
			continue
		}
		if err != nil || jid.User == "" {
			continue
		}
		targets = append(targets, jid)
	}
	return targets
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func unwrapForwardable(msg *waProto.Message) *waProto.Message {
	if msg == nil {
		return nil
	}
	if m := msg.GetEphemeralMessage(); m != nil {
		return unwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessage(); m != nil {
		return unwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessageV2(); m != nil {
		return unwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessageV2Extension(); m != nil {
		return unwrapForwardable(m.GetMessage())
	}
	if m := msg.GetDocumentWithCaptionMessage(); m != nil {
		return unwrapForwardable(m.GetMessage())
	}
	return msg
}

func markForwarded(msg *waProto.Message) *waProto.Message {
	if msg == nil {
		return nil
	}
	fwd := proto.Clone(msg).(*waProto.Message)
	ci := &waProto.ContextInfo{
		IsForwarded:     proto.Bool(true),
		ForwardingScore: proto.Uint32(1),
	}
	switch {
	case fwd.GetConversation() != "":
		fwd = &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text:        proto.String(fwd.GetConversation()),
			ContextInfo: ci,
		}}
	case fwd.GetExtendedTextMessage() != nil:
		fwd.GetExtendedTextMessage().ContextInfo = ci
	case fwd.GetImageMessage() != nil:
		fwd.GetImageMessage().ContextInfo = ci
	case fwd.GetVideoMessage() != nil:
		fwd.GetVideoMessage().ContextInfo = ci
	case fwd.GetAudioMessage() != nil:
		fwd.GetAudioMessage().ContextInfo = ci
	case fwd.GetDocumentMessage() != nil:
		fwd.GetDocumentMessage().ContextInfo = ci
	case fwd.GetStickerMessage() != nil:
		fwd.GetStickerMessage().ContextInfo = ci
	}
	return fwd
}

func forwardMessageTo(ctx *Context, msg *waProto.Message, to types.JID) error {
	_, err := ctx.Client.SendMessage(context.Background(), to, msg, whatsmeow.SendRequestExtra{Timeout: sendTimeout})
	return err
}

func forwardCmd(ctx *Context) error {
	quoted := quotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(T().ForwardUsage)
		return nil
	}
	targets := parseForwardTargets(ctx.Text)
	if len(targets) == 0 {
		ctx.Reply(T().ForwardNoTarget)
		return nil
	}
	fwd := markForwarded(unwrapForwardable(quoted))
	done := 0
	for _, to := range targets {
		if err := forwardMessageTo(ctx, fwd, to); err == nil {
			done++
		}
		time.Sleep(1200 * time.Millisecond)
	}
	if done == 0 {
		ctx.Reply(T().ForwardFailed)
		return nil
	}
	ctx.Reply(fmt.Sprintf(T().ForwardDone, done))
	return nil
}

func saveCmd(ctx *Context) error {
	quoted := quotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(T().ForwardUsage)
		return nil
	}
	fwd := markForwarded(unwrapForwardable(quoted))
	if err := forwardMessageTo(ctx, fwd, ctx.Event.Info.Sender); err != nil {
		ctx.Reply(fmt.Sprintf(T().SaveMsgFailed, err.Error()))
		return nil
	}
	ctx.Reply(T().SaveDone)
	return nil
}
