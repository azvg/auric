package plugins

import (
	"fmt"
	"strconv"
	"strings"
)

func stylizeText(text, fontName string) string {
	font, ok := fancyFonts[fontName]
	if !ok {
		return text
	}
	var sb strings.Builder
	for _, r := range text {
		if mapped, ok := font[r]; ok {
			sb.WriteString(mapped)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func stylizeAll(text string) string {
	var sb strings.Builder
	for i, name := range fancyFontOrder {
		fmt.Fprintf(&sb, "%d %s\n", i+1, stylizeText(text, name))
	}
	return strings.TrimRight(sb.String(), "\n")
}

func init() {
	Register(&Command{
		Pattern:  "fancy",
		Category: "utility",
		Func: func(ctx *Context) error {
			quoted := quotedMsg(ctx)
			replyText := ""
			if quoted != nil {
				replyText = strings.TrimSpace(quoted.GetConversation())
				if replyText == "" {
					replyText = strings.TrimSpace(quoted.GetExtendedTextMessage().GetText())
				}
			}
			match := strings.TrimSpace(ctx.Text)
			if match == "" && replyText == "" {
				ctx.Reply(T().FancyUsage)
				return nil
			}
			if replyText != "" {
				n, err := strconv.Atoi(match)
				if err != nil || n < 1 || n > len(fancyFontOrder) {
					ctx.Reply(T().FancyInvalid)
					return nil
				}
				ctx.Reply(stylizeText(replyText, fancyFontOrder[n-1]))
				return nil
			}
			ctx.Reply(stylizeAll(match))
			return nil
		},
	})
}
