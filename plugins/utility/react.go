package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

func parseChannelLink(raw string) (invite string, serverID int, ok bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	raw = strings.TrimPrefix(raw, "whatsapp.com/channel/")
	raw = strings.TrimPrefix(raw, "www.whatsapp.com/channel/")
	parts := strings.Split(strings.Trim(raw, "/"), "/")
	if len(parts) != 2 {
		return "", 0, false
	}
	id, err := strconv.Atoi(parts[1])
	if err != nil || id < 0 {
		return "", 0, false
	}
	return parts[0], id, true
}

func init() {
	core.Register(&core.Command{
		Pattern:  "react",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			emoji := strings.TrimSpace(ctx.Text)
			ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
			if emoji == "" || ci == nil || ci.GetStanzaID() == "" {
				ctx.Reply(core.T().ReactUsage)
				return nil
			}
			sender, err := types.ParseJID(ci.GetParticipant())
			if err != nil {
				sender = ctx.Event.Info.Sender
			}
			msg := ctx.Client.BuildReaction(ctx.Event.Info.Chat, sender.ToNonAD(), ci.GetStanzaID(), emoji)
			if _, err := ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, msg); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().ReactFailed, err.Error()))
				return nil
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "creact",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			parts := strings.SplitN(ctx.Text, ",", 2)
			if len(parts) != 2 {
				ctx.Reply(core.T().CreactUsage)
				return nil
			}
			link := strings.TrimSpace(parts[0])
			emoji := strings.TrimSpace(parts[1])
			if emoji == "" {
				ctx.Reply(core.T().CreactUsage)
				return nil
			}
			var channelJID types.JID
			var serverID int
			if strings.Contains(link, "@newsletter") {
				segs := strings.Split(strings.Trim(link, "/"), "/")
				if len(segs) != 2 {
					ctx.Reply(core.T().CreactUsage)
					return nil
				}
				jid, err := types.ParseJID(segs[0])
				if err != nil {
					ctx.Reply(core.T().CreactUsage)
					return nil
				}
				id, err := strconv.Atoi(segs[1])
				if err != nil || id < 0 {
					ctx.Reply(core.T().CreactUsage)
					return nil
				}
				channelJID, serverID = jid, id
			} else {
				invite, id, ok := parseChannelLink(link)
				if !ok {
					ctx.Reply(core.T().CreactUsage)
					return nil
				}
				info, err := ctx.Client.GetNewsletterInfoWithInvite(context.Background(), invite)
				if err != nil || info == nil {
					ctx.Reply(fmt.Sprintf(core.T().CreactFailed, "channel not found"))
					return nil
				}
				channelJID, serverID = info.ID, id
			}
			if err := ctx.Client.NewsletterSendReaction(context.Background(), channelJID, types.MessageServerID(serverID), emoji, ""); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().CreactFailed, err.Error()))
				return nil
			}
			return nil
		},
	})
}
