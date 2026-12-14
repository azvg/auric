package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func fetchURLBytes(url string) ([]byte, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

var inviteLinkRe = regexp.MustCompile(`(?i)chat\.whatsapp\.com/([0-9A-Za-z]{20,24})`)

func inviteCodeFromText(text string) string {
	m := inviteLinkRe.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return m[1]
}

func formatGroupInfo(gi *types.GroupInfo) string {
	owner := gi.OwnerPN.User
	if owner == "" {
		owner = gi.OwnerJID.User
	}
	size := gi.ParticipantCount
	if size == 0 {
		size = len(gi.Participants)
	}
	created := gi.GroupCreated.In(time.Local).Format("02 Jan 2006, 15:04")
	desc := gi.Topic
	if desc == "" {
		desc = "-"
	}
	return fmt.Sprintf(core.T().GinfoDetails, gi.Name, gi.JID.User, owner, size, created, desc)
}

func sendGroupInfoWithPicture(ctx *core.Context, gi *types.GroupInfo) {
	caption := formatGroupInfo(gi)
	picInfo, err := ctx.Client.GetProfilePictureInfo(context.Background(), gi.JID, &whatsmeow.GetProfilePictureParams{Preview: false})
	if err != nil || picInfo == nil || picInfo.URL == "" {
		ctx.Reply(caption)
		return
	}
	imgData, err := fetchURLBytes(picInfo.URL)
	if err != nil {
		ctx.Reply(caption)
		return
	}
	uploaded, err := ctx.Client.Upload(context.Background(), imgData, whatsmeow.MediaImage)
	if err != nil {
		ctx.Reply(caption)
		return
	}
	id := ctx.Client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(imgData))),
				Mimetype:      proto.String("image/jpeg"),
				Caption:       proto.String(caption),
			},
		},
		ID: id,
	})
}

func resolveGroupJID(ctx *core.Context, token string) (types.JID, bool) {
	token = strings.TrimSpace(token)
	if code := inviteCodeFromText(token); code != "" {
		gi, err := ctx.Client.GetGroupInfoFromLink(context.Background(), code)
		if err != nil || gi == nil {
			return types.JID{}, false
		}
		return gi.JID, true
	}
	if strings.Contains(token, "@") {
		jid, err := types.ParseJID(token)
		if err != nil || jid.Server != types.GroupServer {
			return types.JID{}, false
		}
		return jid, true
	}
	return types.JID{}, false
}

func nonAdminMembers(gi *types.GroupInfo) []types.JID {
	var out []types.JID
	for _, p := range gi.Participants {
		if p.IsAdmin || p.IsSuperAdmin {
			continue
		}
		out = append(out, p.JID.ToNonAD())
	}
	return out
}

func intersectMembers(lists [][]types.JID) []types.JID {
	if len(lists) == 0 {
		return nil
	}
	counts := map[string]int{}
	first := map[string]types.JID{}
	for _, jid := range lists[0] {
		counts[jid.String()]++
		first[jid.String()] = jid
	}
	for _, list := range lists[1:] {
		seen := map[string]bool{}
		for _, jid := range list {
			seen[jid.String()] = true
		}
		for k := range counts {
			if !seen[k] {
				delete(counts, k)
			}
		}
	}
	var out []types.JID
	for k := range counts {
		out = append(out, first[k])
	}
	return out
}

func anyMembers(lists [][]types.JID) []types.JID {
	counts := map[string]int{}
	byKey := map[string]types.JID{}
	for _, list := range lists {
		seen := map[string]bool{}
		for _, jid := range list {
			if seen[jid.String()] {
				continue
			}
			seen[jid.String()] = true
			counts[jid.String()]++
			byKey[jid.String()] = jid
		}
	}
	var out []types.JID
	for k, n := range counts {
		if n > 1 {
			out = append(out, byKey[k])
		}
	}
	return out
}

func init() {
	core.Register(&core.Command{
		Pattern:  "add",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			var targets []types.JID
			var display []string
			if strings.TrimSpace(ctx.Text) == "" {
				phone, lid := core.ResolveTarget(ctx, "")
				if phone == "" && lid == "" {
					ctx.Reply(core.MenuHeader("add") + core.T().AddUsage)
					return nil
				}
				targets = append(targets, targetJID(phone, lid))
				display = append(display, displayUser(phone, lid))
			} else {
				for _, token := range strings.FieldsFunc(ctx.Text, func(r rune) bool { return r == ',' || r == ' ' }) {
					phone, lid := core.ResolveJIDString(strings.TrimPrefix(token, "@"))
					if phone == "" && lid == "" {
						continue
					}
					targets = append(targets, targetJID(phone, lid))
					display = append(display, displayUser(phone, lid))
				}
			}
			if len(targets) == 0 {
				ctx.Reply(core.MenuHeader("add") + core.T().AddUsage)
				return nil
			}
			ctx.Reply(core.T().AddWarn)
			link, _ := ctx.Client.GetGroupInviteLink(context.Background(), ctx.Event.Info.Chat, false)
			for i, target := range targets {
				_, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
					[]types.JID{target}, whatsmeow.ParticipantChangeAdd)
				if err != nil {
					if link != "" {
						id := ctx.Client.GenerateMessageID()
						core.EnqueueSend(core.SendTask{
							Client: ctx.Client,
							To:     target,
							Msg:    &waProto.Message{Conversation: proto.String("https://chat.whatsapp.com/" + link)},
							ID:     id,
						})
					}
					ctx.Reply(core.T().AddFailed)
					continue
				}
				ctx.Reply(fmt.Sprintf(core.T().AddOK, display[i]))
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "revoke",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			if _, err := ctx.Client.GetGroupInviteLink(context.Background(), ctx.Event.Info.Chat, true); err != nil {
				return err
			}
			ctx.Reply(core.T().RevokeOK)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "ginfo",
		Category: "group",
		Func: func(ctx *core.Context) error {
			arg := strings.TrimSpace(ctx.Text)
			if arg == "" {
				if ctx.Event.Info.Chat.Server != types.GroupServer {
					ctx.Reply(core.MenuHeader("ginfo") + core.T().GinfoUsage)
					return nil
				}
				gi, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Event.Info.Chat)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().GroupInfoFailed, err.Error()))
					return nil
				}
				sendGroupInfoWithPicture(ctx, gi)
				return nil
			}
			code := inviteCodeFromText(arg)
			if code == "" {
				code = arg
			}
			gi, err := ctx.Client.GetGroupInfoFromLink(context.Background(), code)
			if err != nil {
				ctx.Reply(core.T().GinfoInvalidLink)
				return nil
			}
			sendGroupInfoWithPicture(ctx, gi)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "common",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			lower := strings.ToLower(ctx.Text)
			kick := strings.Contains(lower, "kick") && !strings.Contains(lower, "kickall")
			kickAll := strings.Contains(lower, "kickall")
			anyMode := false
			for _, w := range strings.Fields(lower) {
				if w == "any" {
					anyMode = true
				}
			}
			skipIdx := strings.Index(lower, "skip")
			var skipTokens []string
			mainText := ctx.Text
			if skipIdx >= 0 {
				skipTokens = strings.Fields(ctx.Text[skipIdx+len("skip"):])
				mainText = ctx.Text[:skipIdx]
			}
			var groupJIDs []types.JID
			seenGroups := map[string]bool{}
			addGroup := func(jid types.JID) {
				if jid.IsEmpty() || seenGroups[jid.String()] {
					return
				}
				seenGroups[jid.String()] = true
				groupJIDs = append(groupJIDs, jid)
			}
			for _, token := range strings.FieldsFunc(mainText, func(r rune) bool { return r == ',' || r == ' ' }) {
				switch strings.ToLower(token) {
				case "kick", "kickall", "any":
					continue
				}
				if jid, ok := resolveGroupJID(ctx, token); ok {
					addGroup(jid)
				}
			}
			addGroup(ctx.Event.Info.Chat)
			if len(groupJIDs) < 2 {
				ctx.Reply(core.MenuHeader("common") + core.T().CommonUsage)
				return nil
			}
			var lists [][]types.JID
			for _, gid := range groupJIDs {
				gi, err := ctx.Client.GetGroupInfo(context.Background(), gid)
				if err != nil {
					continue
				}
				lists = append(lists, nonAdminMembers(gi))
			}
			if len(lists) < 2 {
				ctx.Reply(core.MenuHeader("common") + core.T().CommonUsage)
				return nil
			}
			var common []types.JID
			if anyMode {
				common = anyMembers(lists)
			} else {
				common = intersectMembers(lists)
			}
			if len(common) == 0 {
				ctx.Reply(core.T().CommonNone)
				return nil
			}
			if kickAll {
				skipGroups := map[string]bool{}
				for _, token := range skipTokens {
					if jid, ok := resolveGroupJID(ctx, token); ok {
						skipGroups[jid.String()] = true
					}
				}
				anySkip := len(skipTokens) == 0 && skipIdx >= 0
				removed := 0
				keptOnce := map[string]bool{}
				for _, gid := range groupJIDs {
					if skipGroups[gid.String()] {
						continue
					}
					gi, err := ctx.Client.GetGroupInfo(context.Background(), gid)
					if err != nil {
						continue
					}
					var toKick []types.JID
					for _, member := range common {
						if !containsJID(gi.Participants, member) {
							continue
						}
						if anySkip {
							if keptOnce[member.String()] {
								toKick = append(toKick, member)
							} else {
								keptOnce[member.String()] = true
							}
							continue
						}
						toKick = append(toKick, member)
					}
					if len(toKick) == 0 {
						continue
					}
					if _, err := ctx.Client.UpdateGroupParticipants(context.Background(), gid,
						toKick, whatsmeow.ParticipantChangeRemove); err == nil {
						removed += len(toKick)
					}
				}
				ctx.Reply(fmt.Sprintf(core.T().CommonKickOK, removed))
				return nil
			}
			if kick {
				if _, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Event.Info.Chat,
					common, whatsmeow.ParticipantChangeRemove); err != nil {
					return err
				}
				ctx.Reply(fmt.Sprintf(core.T().CommonKickOK, len(common)))
				return nil
			}
			var sb strings.Builder
			var mentions []string
			for i, member := range common {
				fmt.Fprintf(&sb, "%d. @%s\n", i+1, member.User)
				mentions = append(mentions, member.String())
			}
			core.SendMention(ctx, strings.TrimRight(sb.String(), "\n"), mentions)
			return nil
		},
	})
}

func targetJID(phone, lid string) types.JID {
	if phone != "" {
		return types.NewJID(phone, types.DefaultUserServer)
	}
	return types.NewJID(lid, types.HiddenUserServer)
}

func displayUser(phone, lid string) string {
	if phone != "" {
		return phone
	}
	return lid
}

func containsJID(participants []types.GroupParticipant, jid types.JID) bool {
	for _, p := range participants {
		if p.JID.ToNonAD() == jid.ToNonAD() {
			return true
		}
		if p.PhoneNumber.ToNonAD() == jid.ToNonAD() {
			return true
		}
		if p.LID.ToNonAD() == jid.ToNonAD() {
			return true
		}
	}
	return false
}
