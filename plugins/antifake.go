package plugins

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const antifakeDefaultCodes = "^(1|9944|64|62|7|44|92|48|52|36|60|65|972|33|56|49|38|51)"

var fakePatternRe = regexp.MustCompile(`^\((.*)\)$`)

func parseFakeCodes(pattern string) ([]string, bool) {
	pattern = strings.TrimPrefix(strings.TrimSpace(pattern), "^")
	m := fakePatternRe.FindStringSubmatch(pattern)
	if m == nil {
		return nil, false
	}
	var codes []string
	whitelist := false
	for _, p := range strings.Split(m[1], "|") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "!") {
			whitelist = true
		}
		codes = append(codes, p)
	}
	return codes, whitelist
}

func buildFakePattern(codes []string) string {
	return "^(" + strings.Join(codes, "|") + ")"
}

func fakeCodesDisplay(codes []string) []string {
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		out = append(out, strings.TrimPrefix(c, "!"))
	}
	return out
}

func shouldRemoveFake(enabled bool, pattern, number string) bool {
	if !enabled {
		return false
	}
	number = strings.ReplaceAll(number, "+", "")
	if pattern == "" {
		pattern = antifakeDefaultCodes
	}
	codes, whitelist := parseFakeCodes(pattern)
	if len(codes) == 0 {
		return false
	}
	var testCodes []string
	if whitelist {
		for _, c := range codes {
			testCodes = append(testCodes, strings.TrimPrefix(c, "!"))
		}
	} else {
		testCodes = codes
	}
	re, err := regexp.Compile("^(" + strings.Join(testCodes, "|") + ")")
	if err != nil {
		return false
	}
	matched := re.MatchString(number)
	if whitelist {
		return !matched
	}
	return matched
}

func HandleAntifakeJoin(client *whatsmeow.Client, evt *events.GroupInfo) {
	if len(evt.Join) == 0 {
		return
	}
	chatJID := evt.JID.String()
	cfg := GetAntifake(chatJID)
	if !cfg.enabled {
		return
	}
	if client.Store == nil || client.Store.ID == nil {
		return
	}
	botUser := client.Store.ID.User
	group, err := GetCachedGroupInfo(client, evt.JID)
	if err != nil {
		return
	}
	if !BotIsAdmin(group.Participants, OwnerPhone, botUser) {
		return
	}
	for _, joined := range evt.Join {
		if joined.User == botUser {
			continue
		}
		if joined.Server != types.DefaultUserServer {
			continue
		}
		if !shouldRemoveFake(true, cfg.code, joined.User) {
			continue
		}
		client.UpdateGroupParticipants(context.Background(), evt.JID,
			[]types.JID{joined.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
	}
}

func init() {
	Register(&Command{
		Pattern:  "antifake",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			cfg := GetAntifake(chatJID)
			status := "off"
			if cfg.enabled {
				status = "on"
			}
			match := strings.TrimSpace(ctx.Text)
			if match == "" {
				ctx.Reply(fmt.Sprintf(T().AntifakeExample, status))
				return nil
			}
			parts := strings.Fields(match)
			cmd := strings.ToLower(parts[0])
			args := strings.TrimSpace(match[len(parts[0]):])

			switch cmd {
			case "on", "off":
				enabled := cmd == "on"
				code := cfg.code
				if enabled && code == "" {
					code = antifakeDefaultCodes
				}
				SetAntifake(chatJID, enabled, code)
				onOff := "off"
				if enabled {
					onOff = "on"
				}
				ctx.Reply(fmt.Sprintf(T().AntifakeStatus, onOff))
				return nil
			case "list":
				codes, whitelist := parseFakeCodes(cfg.code)
				if len(codes) == 0 {
					ctx.Reply(T().AntifakeNot)
					return nil
				}
				mode := T().AntifakeBlacklistMode
				if whitelist {
					mode = T().AntifakeWhitelistMode
				}
				var sb strings.Builder
				sb.WriteString("*" + mode + "*\n\n")
				for i, c := range fakeCodesDisplay(codes) {
					mark := "🚫"
					if whitelist {
						mark = "✅"
					}
					fmt.Fprintf(&sb, "%d. %s %s\n", i+1, mark, c)
				}
				ctx.Reply(strings.TrimRight(sb.String(), "\n"))
				return nil
			case "allow", "disallow":
				if args == "" {
					if cmd == "allow" {
						ctx.Reply(T().AntifakeAllowPrompt)
					} else {
						ctx.Reply(T().AntifakeDisallowPrompt)
					}
					return nil
				}
				existing, existingWhitelist := parseFakeCodes(cfg.code)
				if cmd == "allow" && len(existing) > 0 && !existingWhitelist {
					ctx.Reply(T().AntifakeConflictWhitelist)
					return nil
				}
				if cmd == "disallow" && len(existing) > 0 && existingWhitelist {
					ctx.Reply(T().AntifakeConflictBlacklist)
					return nil
				}
				seen := map[string]bool{}
				var merged []string
				for _, c := range existing {
					if !seen[c] {
						seen[c] = true
						merged = append(merged, c)
					}
				}
				var added []string
				for _, raw := range strings.Split(args, ",") {
					c := strings.TrimSpace(strings.TrimPrefix(raw, "+"))
					if c == "" {
						continue
					}
					if cmd == "allow" {
						c = "!" + c
					}
					if !seen[c] {
						seen[c] = true
						merged = append(merged, c)
						added = append(added, strings.TrimPrefix(c, "!"))
					}
				}
				SetAntifake(chatJID, true, buildFakePattern(merged))
				if cmd == "allow" {
					ctx.Reply(fmt.Sprintf(T().AntifakeWhitelistOK, strings.Join(added, ", ")))
				} else {
					ctx.Reply(fmt.Sprintf(T().AntifakeBlacklistOK, strings.Join(added, ", ")))
				}
				return nil
			case "remove":
				if args == "" {
					ctx.Reply(T().AntifakeRemovePrompt)
					return nil
				}
				existing, existingWhitelist := parseFakeCodes(cfg.code)
				toRemove := map[string]bool{}
				for _, raw := range strings.Split(args, ",") {
					c := strings.TrimSpace(strings.TrimPrefix(raw, "+"))
					if c == "" {
						continue
					}
					if existingWhitelist {
						c = "!" + c
					}
					toRemove[c] = true
				}
				var kept []string
				for _, c := range existing {
					if !toRemove[c] {
						kept = append(kept, c)
					}
				}
				pattern := ""
				if len(kept) > 0 {
					pattern = buildFakePattern(kept)
				}
				SetAntifake(chatJID, cfg.enabled, pattern)
				ctx.Reply(fmt.Sprintf(T().AntifakeRemoved, args))
				return nil
			case "clear":
				SetAntifake(chatJID, false, "")
				ctx.Reply(T().AntifakeCleared)
				return nil
			default:
				ctx.Reply(fmt.Sprintf(T().AntifakeExample, status))
				return nil
			}
		},
	})
}

func init() {
	RegisterGroupInfoHook(HandleAntifakeJoin)
}
