package plugins

import (
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

var botStartTime = time.Now()

var fancyMap = map[rune]string{
	'0': "𝟶", '1': "𝟷", '2': "𝟸", '3': "𝟹", '4': "𝟺",
	'5': "𝟻", '6': "𝟼", '7': "𝟽", '8': "𝟾", '9': "𝟿",
	'a': "ᴀ", 'b': "ʙ", 'c': "ᴄ", 'd': "ᴅ", 'e': "ᴇ",
	'f': "ғ", 'g': "ɢ", 'h': "ʜ", 'i': "ɪ", 'j': "ᴊ",
	'k': "ᴋ", 'l': "ʟ", 'm': "ᴍ", 'n': "ɴ", 'o': "ᴏ",
	'p': "ᴘ", 'q': "ǫ", 'r': "ʀ", 's': "s", 't': "ᴛ",
	'u': "ᴜ", 'v': "ᴠ", 'w': "ᴡ", 'x': "x", 'y': "ʏ",
	'z': "ᴢ",
}

func toFancy(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if mapped, ok := fancyMap[r]; ok {
			b.WriteString(mapped)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cmdLines(cmds []*Command) string {
	var sb strings.Builder
	for _, cmd := range cmds {
		line := toFancy(cmd.Pattern)
		if len(cmd.Aliases) > 0 {
			parts := make([]string, len(cmd.Aliases))
			for i, a := range cmd.Aliases {
				parts[i] = toFancy(a)
			}
			line += "  [" + strings.Join(parts, ", ") + "]"
		}
		sb.WriteString("│ ◈ " + line + "\n")
	}
	return sb.String()
}

func CategoryMenu(cat string) string {
	cmds := categoryMap[strings.ToLower(cat)]
	if len(cmds) == 0 {
		return ""
	}
	return categorySection(cat, cmds)
}

func categorySection(cat string, cmds []*Command) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("╭─〔 *✦ %s ✦* 〕 〔%d〕\n", toFancy(cat), len(cmds)))
	sb.WriteString(cmdLines(cmds))
	sb.WriteString("╰────────────────⊷")
	return sb.String()
}

func menuInfoRow(label, value string) string {
	const width = 8
	pad := width - utf8.RuneCountInString(label)
	if pad < 0 {
		pad = 0
	}
	return "┃ *" + label + "*" + strings.Repeat(" ", pad) + " : `" + value + "`\n"
}

func fullMenuHeader(pushName, prefix string, now time.Time, totalCmds int) string {
	var sb strings.Builder
	sb.WriteString("╭═══〔 Auric 〕═══⊷\n")
	sb.WriteString(menuInfoRow("ᴘʀᴇғɪx", prefix))
	sb.WriteString(menuInfoRow("ᴜsᴇʀ", pushName))
	sb.WriteString(menuInfoRow("ᴛɪᴍᴇ", now.Format("03:04 PM")))
	sb.WriteString(menuInfoRow("ᴅᴀʏ", toFancy(now.Weekday().String())))
	sb.WriteString(menuInfoRow("ᴅᴀᴛᴇ", now.Format("02/01/2006")))
	sb.WriteString(menuInfoRow("ᴄᴏᴍᴍᴀɴᴅs", fmt.Sprintf("%d", totalCmds)))
	sb.WriteString(menuInfoRow("ᴜᴘᴛɪᴍᴇ", formatUptime()))
	sb.WriteString(menuInfoRow("ᴍᴏᴅᴇ", toFancy(string(BotSettings.GetMode()))))
	sb.WriteString(menuInfoRow("ᴘʟᴀᴛғᴏʀᴍ", getOS()))
	sb.WriteString("╰════════════════⊷\n")
	return sb.String()
}

func CommandCount() int {
	return len(registry)
}

func formatUptime() string {
	d := time.Since(botStartTime)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%dʜ %dᴍ %ds", h, m, s)
}

func getRamMB() uint64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.Alloc / 1024 / 1024
}

func getOS() string {
	switch runtime.GOOS {
	case "linux":
		return "ᴠᴘs (Linux)"
	case "darwin":
		return "ᴍᴀᴄᴏs"
	case "android":
		return "ᴀɴᴅʀᴏɪᴅ"
	default:
		return runtime.GOOS
	}
}

func init() {
	Register(&Command{
		Pattern:  "menu",
		Aliases:  []string{"help", "list"},
		Category: "utility",
		Func: func(ctx *Context) error {
			pushName := ctx.Event.Info.PushName
			if pushName == "" {
				pushName = ctx.Event.Info.Sender.User
			}

			now := time.Now()
			prefixes := BotSettings.GetPrefixes()
			prefix := "."
			if len(prefixes) > 0 && prefixes[0] != "" {
				prefix = prefixes[0]
			}

			var sb strings.Builder
			sb.WriteString(fullMenuHeader(pushName, strings.Join(prefixes, " "), now, len(registry)))

			var catOrder []string
			catMap := map[string][]*Command{}
			for _, cmd := range registry {
				cat := cmd.Category
				if cat == "" {
					cat = "general"
				}
				if _, exists := catMap[cat]; !exists {
					catOrder = append(catOrder, cat)
				}
				catMap[cat] = append(catMap[cat], cmd)
			}

			for _, cat := range catOrder {
				sb.WriteString("\n")
				sb.WriteString(categorySection(cat, catMap[cat]))
				sb.WriteString("\n")
			}

			sb.WriteString("💡 Tip: send `" + prefix + "<category>` (e.g. `" + prefix + "group`) to see only that category.\n")
			sb.WriteString("Send `" + prefix + "menu` anytime to see this list again.")

			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})
}
