package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func withMentions(msg *waProto.Message, mentions []string) *waProto.Message {
	out := proto.Clone(msg).(*waProto.Message)
	setCtx := func(ci **waProto.ContextInfo) {
		if *ci == nil {
			*ci = &waProto.ContextInfo{}
		}
		(*ci).MentionedJID = mentions
		(*ci).ForwardingScore = proto.Uint32(1)
		(*ci).IsForwarded = proto.Bool(true)
	}
	switch {
	case out.GetConversation() != "":
		out = &waProto.Message{
			ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text:        proto.String(out.GetConversation()),
				ContextInfo: &waProto.ContextInfo{MentionedJID: mentions},
			},
		}
	case out.GetExtendedTextMessage() != nil:
		setCtx(&out.GetExtendedTextMessage().ContextInfo)
	case out.GetImageMessage() != nil:
		setCtx(&out.GetImageMessage().ContextInfo)
	case out.GetVideoMessage() != nil:
		setCtx(&out.GetVideoMessage().ContextInfo)
	case out.GetAudioMessage() != nil:
		setCtx(&out.GetAudioMessage().ContextInfo)
	case out.GetDocumentMessage() != nil:
		setCtx(&out.GetDocumentMessage().ContextInfo)
	case out.GetStickerMessage() != nil:
		setCtx(&out.GetStickerMessage().ContextInfo)
	default:
		text := out.GetExtendedTextMessage().GetText()
		if text == "" {
			text = out.GetImageMessage().GetCaption()
		}
		if text == "" {
			text = out.GetVideoMessage().GetCaption()
		}
		if text != "" {
			out = &waProto.Message{
				ExtendedTextMessage: &waProto.ExtendedTextMessage{
					Text:        proto.String(text),
					ContextInfo: &waProto.ContextInfo{MentionedJID: mentions},
				},
			}
		}
	}
	return out
}

func init() {
	core.Register(&core.Command{
		Pattern:  "tag",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			match := strings.ToLower(strings.TrimSpace(ctx.Text))
			var targets []types.GroupParticipant
			switch match {
			case "all":
				targets = group.Participants
			case "admin", "admins":
				for _, p := range group.Participants {
					if p.IsAdmin || p.IsSuperAdmin {
						targets = append(targets, p)
					}
				}
			case "notadmin", "not admins":
				for _, p := range group.Participants {
					if !p.IsAdmin && !p.IsSuperAdmin {
						targets = append(targets, p)
					}
				}
			}
			if targets != nil {
				var sb strings.Builder
				var mentions []string
				for i, p := range targets {
					user := p.PhoneNumber.User
					if user == "" {
						user = p.JID.User
					}
					if match == "all" {
						fmt.Fprintf(&sb, "%d. @%s\n", i+1, user)
					} else {
						fmt.Fprintf(&sb, "@%s\n", user)
					}
					mentions = append(mentions, p.JID.ToNonAD().String())
				}
				if len(targets) == 0 {
					ctx.Reply(core.T().TagUsage)
					return nil
				}
				core.SendMention(ctx, strings.TrimRight(sb.String(), "\n"), mentions)
				return nil
			}
			allJIDs := make([]string, 0, len(group.Participants))
			for _, p := range group.Participants {
				allJIDs = append(allJIDs, p.JID.ToNonAD().String())
			}
			if ctx.Text != "" {
				core.SendMention(ctx, ctx.Text, allJIDs)
				return nil
			}
			quoted := core.QuotedMsg(ctx)
			if quoted == nil {
				ctx.Reply(core.MenuHeader("tag") + core.T().TagUsage)
				return nil
			}
			quotedText := quoted.GetConversation()
			if quotedText == "" {
				quotedText = quoted.GetExtendedTextMessage().GetText()
			}
			if quotedText == "" {
				quotedText = quoted.GetImageMessage().GetCaption()
			}
			if quotedText == "" {
				quotedText = quoted.GetVideoMessage().GetCaption()
			}
			if quotedText != "" {
				core.SendMention(ctx, quotedText, allJIDs)
				return nil
			}
			id := ctx.Client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{
				Client: ctx.Client,
				To:     ctx.Event.Info.Chat,
				Msg:    withMentions(quoted, allJIDs),
				ID:     id,
			})
			return nil
		},
	})
}
