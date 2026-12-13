package misc

import (
	"auric/plugins/core"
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
	core.Register(&core.Command{Pattern: "forward", Category: "misc", Func: forwardCmd})
	core.Register(&core.Command{Pattern: "save", Category: "misc", Func: saveCmd})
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
		} else if core.IsAllDigits(f) {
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

func forwardMessageTo(ctx *core.Context, msg *waProto.Message, to types.JID) error {
	_, err := ctx.Client.SendMessage(context.Background(), to, msg, whatsmeow.SendRequestExtra{Timeout: core.SendTimeout})
	return err
}

func forwardCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(core.T().ForwardUsage)
		return nil
	}
	targets := parseForwardTargets(ctx.Text)
	if len(targets) == 0 {
		ctx.Reply(core.T().ForwardNoTarget)
		return nil
	}
	fwd := markForwarded(core.UnwrapForwardable(quoted))
	done := 0
	for _, to := range targets {
		if err := forwardMessageTo(ctx, fwd, to); err == nil {
			done++
		}
		time.Sleep(1200 * time.Millisecond)
	}
	if done == 0 {
		ctx.Reply(core.T().ForwardFailed)
		return nil
	}
	ctx.Reply(fmt.Sprintf(core.T().ForwardDone, done))
	return nil
}

func saveCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(core.T().ForwardUsage)
		return nil
	}
	fwd := markForwarded(core.UnwrapForwardable(quoted))
	if err := forwardMessageTo(ctx, fwd, ctx.Event.Info.Sender); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().SaveMsgFailed, err.Error()))
		return nil
	}
	ctx.Reply(core.T().SaveDone)
	return nil
}
