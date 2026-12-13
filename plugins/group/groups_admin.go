package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "promote",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			arg := ctx.Text
			phone, lid := core.ResolveTarget(ctx, arg)
			if phone == "" && lid == "" {
				if arg == "" {
					ctx.Reply(core.MenuHeader("promote") + core.T().PromoteUsage)
				} else {
					ctx.Reply(core.T().UserResolveFail)
				}
				return nil
			}
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			p := core.FindParticipant(group.Participants, phone, lid)
			if p == nil {
				ctx.Reply(core.T().UserNotFound)
				return nil
			}
			if p.IsAdmin || p.IsSuperAdmin {
				ctx.Reply(core.T().PromoteAlreadyAdmin)
				return nil
			}
			targetJID := p.JID.ToNonAD()
			_, err = ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
				[]types.JID{targetJID}, whatsmeow.ParticipantChangePromote)
			if err != nil {
				return err
			}
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(core.T().PromoteOK, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "demote",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			arg := ctx.Text
			phone, lid := core.ResolveTarget(ctx, arg)
			if phone == "" && lid == "" {
				if arg == "" {
					ctx.Reply(core.MenuHeader("demote") + core.T().DemoteUsage)
				} else {
					ctx.Reply(core.T().UserResolveFail)
				}
				return nil
			}
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			p := core.FindParticipant(group.Participants, phone, lid)
			if p == nil {
				ctx.Reply(core.T().UserNotFound)
				return nil
			}
			if p.IsSuperAdmin {
				ctx.Reply(core.T().DemoteSuperAdmin)
				return nil
			}
			if !p.IsAdmin {
				ctx.Reply(core.T().DemoteNotAdmin)
				return nil
			}
			targetJID := p.JID.ToNonAD()
			_, err = ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
				[]types.JID{targetJID}, whatsmeow.ParticipantChangeDemote)
			if err != nil {
				return err
			}
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(core.T().DemoteOK, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "kick",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			arg := ctx.Text
			phone, lid := core.ResolveTarget(ctx, arg)
			if phone == "" && lid == "" {
				if arg == "" {
					ctx.Reply(core.MenuHeader("kick") + core.T().KickUsage)
				} else {
					ctx.Reply(core.T().UserResolveFail)
				}
				return nil
			}
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			p := core.FindParticipant(group.Participants, phone, lid)
			if p == nil {
				ctx.Reply(core.T().UserNotFound)
				return nil
			}
			if p.IsSuperAdmin {
				ctx.Reply(core.T().KickSuperAdmin)
				return nil
			}
			targetJID := p.JID.ToNonAD()
			_, err = ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
				[]types.JID{targetJID}, whatsmeow.ParticipantChangeRemove)
			if err != nil {
				return err
			}
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(core.T().KickOK, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "kickall",
		IsGroup:  true,
		IsAdmin:  true,
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			var toKick []types.JID
			for _, p := range group.Participants {
				if !p.IsSuperAdmin {
					toKick = append(toKick, p.JID.ToNonAD())
				}
			}
			ctx.Reply(fmt.Sprintf(core.T().KickAllStart, len(toKick)))
			for i := 0; i < len(toKick); i += 20 {
				end := i + 20
				if end > len(toKick) {
					end = len(toKick)
				}
				ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
					toKick[i:end], whatsmeow.ParticipantChangeRemove)
			}
			ctx.Reply(core.T().KickAllDone)
			ctx.Client.LeaveGroup(context.Background(), ctx.Event.Info.Chat)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "mute",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			if group.IsAnnounce {
				ctx.Reply(core.T().MuteAlready)
				return nil
			}
			if err := ctx.Client.SetGroupAnnounce(context.Background(), ctx.Event.Info.Chat, true); err != nil {
				return err
			}
			ctx.Reply(core.T().MuteOK)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "unmute",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}
			if !group.IsAnnounce {
				ctx.Reply(core.T().UnmuteNotMuted)
				return nil
			}
			if err := ctx.Client.SetGroupAnnounce(context.Background(), ctx.Event.Info.Chat, false); err != nil {
				return err
			}
			ctx.Reply(core.T().UnmuteOK)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "messages",
		Category: "group",
		Func: func(ctx *core.Context) error {
			rows, err := core.SettingsDB.Query(
				`SELECT chat_jid, COUNT(*) as cnt FROM message_secrets WHERE chat_jid != 'status@broadcast' GROUP BY chat_jid ORDER BY cnt DESC LIMIT 30`,
			)
			if err != nil {
				return err
			}
			defer rows.Close()

			var sb strings.Builder
			sb.WriteString(core.T().MessagesHeader)
			n := 0
			for rows.Next() {
				var jidStr string
				var cnt int
				if err := rows.Scan(&jidStr, &cnt); err != nil {
					continue
				}
				if strings.HasSuffix(jidStr, "@bot") {
					continue
				}
				var name string
				if strings.HasSuffix(jidStr, "@g.us") {
					parsed, err := types.ParseJID(jidStr)
					if err == nil {
						if gi, err := ctx.Client.GetGroupInfo(context.Background(), parsed); err == nil {
							name = gi.Name
						}
					}
				} else if strings.HasSuffix(jidStr, "@s.whatsapp.net") {
					var pushName string
					core.SettingsDB.QueryRow(`SELECT push_name FROM contacts WHERE their_jid = ?`, jidStr).Scan(&pushName)
					if pushName != "" {
						name = pushName
					}
				} else if strings.HasSuffix(jidStr, "@lid") {
					userPart := strings.TrimSuffix(jidStr, "@lid")
					var pushName string
					core.SettingsDB.QueryRow(
						`SELECT c.push_name FROM lid_map l JOIN contacts c ON c.their_jid = l.pn || '@s.whatsapp.net' WHERE l.lid = ?`,
						userPart,
					).Scan(&pushName)
					if pushName != "" {
						name = pushName
					}
				}
				if name == "" {
					continue
				}
				n++
				fmt.Fprintf(&sb, core.T().MsgCountRow, n, name, cnt)
			}
			if n == 0 {
				ctx.Reply(core.T().MessagesEmpty)
				return nil
			}
			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "active",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			rows, err := core.SettingsDB.Query(
				`SELECT sender_jid, COUNT(*) as cnt FROM message_secrets WHERE chat_jid = ? GROUP BY sender_jid ORDER BY cnt DESC LIMIT 20`,
				chatJID,
			)
			if err != nil {
				return err
			}
			defer rows.Close()

			var sb strings.Builder
			sb.WriteString(core.T().ActiveHeader)
			var mentions []string
			n := 0
			for rows.Next() {
				var senderJID string
				var cnt int
				if err := rows.Scan(&senderJID, &cnt); err != nil {
					continue
				}
				n++

				userPart := senderJID
				if idx := strings.Index(senderJID, "@"); idx != -1 {
					userPart = senderJID[:idx]
				}
				sb.WriteString(fmt.Sprintf(core.T().MsgCountRowMention, n, userPart, cnt))
				mentions = append(mentions, senderJID)
			}
			if n == 0 {
				ctx.Reply(core.T().ActiveEmpty)
				return nil
			}
			core.SendMention(ctx, strings.TrimRight(sb.String(), "\n"), mentions)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "inactive",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			group, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
				return nil
			}

			chatJID := ctx.Event.Info.Chat.String()
			rows, err := core.SettingsDB.Query(
				`SELECT sender_jid, COUNT(*) as cnt FROM message_secrets WHERE chat_jid = ? GROUP BY sender_jid`,
				chatJID,
			)
			if err != nil {
				return err
			}
			defer rows.Close()

			msgCounts := map[string]int{}
			for rows.Next() {
				var senderJID string
				var cnt int
				if rows.Scan(&senderJID, &cnt) == nil {
					userPart := senderJID
					if idx := strings.Index(senderJID, "@"); idx != -1 {
						userPart = senderJID[:idx]
					}
					msgCounts[userPart] = cnt
				}
			}

			getMsgCount := func(p types.GroupParticipant) int {
				if cnt, ok := msgCounts[p.JID.User]; ok {
					return cnt
				}
				if p.LID.User != "" {
					if cnt, ok := msgCounts[p.LID.User]; ok {
						return cnt
					}
				}
				if p.PhoneNumber.User != "" {
					if cnt, ok := msgCounts[p.PhoneNumber.User]; ok {
						return cnt
					}
				}
				return 0
			}

			type entry struct {
				jid types.GroupParticipant
				cnt int
			}
			var inactive []entry
			for _, p := range group.Participants {
				cnt := getMsgCount(p)
				if cnt == 0 {
					inactive = append(inactive, entry{p, 0})
				}
			}

			if len(inactive) == 0 {
				ctx.Reply(core.T().InactiveEmpty)
				return nil
			}
			if len(inactive) > 20 {
				inactive = inactive[:20]
			}

			var sb strings.Builder
			sb.WriteString(core.T().InactiveHeader)
			var mentions []string
			for i, e := range inactive {

				displayUser := e.jid.PhoneNumber.User
				if displayUser == "" {
					displayUser = e.jid.JID.User
				}
				fullJID := displayUser + "@s.whatsapp.net"
				sb.WriteString(fmt.Sprintf(core.T().MsgCountRowMention, i+1, displayUser, 0))
				mentions = append(mentions, fullJID)
			}
			core.SendMention(ctx, strings.TrimRight(sb.String(), "\n"), mentions)
			return nil
		},
	})
}
