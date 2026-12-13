package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

var isonNumRe = regexp.MustCompile(`\+?\d[\d\s\-]{3,17}\d`)

func parseIsonNumbers(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range isonNumRe.FindAllString(text, -1) {
		var sb strings.Builder
		for _, r := range m {
			if r >= '0' && r <= '9' {
				sb.WriteRune(r)
			}
		}
		num := sb.String()
		if len(num) >= 5 && len(num) <= 15 && !seen[num] {
			seen[num] = true
			out = append(out, num)
		}
	}
	return out
}

func init() {
	core.Register(&core.Command{
		Pattern:  "ison",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			numbers := parseIsonNumbers(ctx.Text)
			if len(numbers) == 0 {
				ctx.Reply(core.T().IsonUsage)
				return nil
			}
			results, err := ctx.Client.IsOnWhatsApp(context.Background(), numbers)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().IsonFailed, err.Error()))
				return nil
			}
			var on, off []types.IsOnWhatsAppResponse
			for _, r := range results {
				if r.IsIn {
					on = append(on, r)
				} else {
					off = append(off, r)
				}
			}
			var msg strings.Builder
			if len(off) > 0 {
				var lines []string
				for _, r := range off {
					lines = append(lines, "+"+r.JID.User)
				}
				fmt.Fprintf(&msg, core.T().IsonNotExist+"\n\n", len(off), strings.Join(lines, "\n"))
			}
			if len(on) > 0 {
				jids := make([]types.JID, 0, len(on))
				for _, r := range on {
					jids = append(jids, r.JID)
				}
				infoMap, _ := ctx.Client.GetUserInfo(context.Background(), jids)
				var withAbout, hidden []string
				for _, r := range on {
					info := infoMap[r.JID]
					num := r.JID.User
					if info.Status != "" {
						withAbout = append(withAbout, fmt.Sprintf(core.T().IsonEntry, num, num, info.Status))
					} else {
						hidden = append(hidden, "+"+num)
					}
				}
				if len(withAbout) > 0 {
					fmt.Fprintf(&msg, core.T().IsonExist+"\n\n", len(withAbout), strings.Join(withAbout, "\n\n"))
				}
				if len(hidden) > 0 {
					fmt.Fprintf(&msg, core.T().IsonPrivacy+"\n\n", len(hidden), strings.Join(hidden, "\n"))
				}
			}
			out := strings.TrimSpace(msg.String())
			if out == "" {
				out = fmt.Sprintf(core.T().IsonNotExist, 0, "")
			}
			ctx.Reply(out)
			return nil
		},
	})
}
