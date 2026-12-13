package utility

import (
	"auric/plugins/core"
	"context"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "poll",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if strings.TrimSpace(ctx.Text) == "" {
				ctx.Reply(core.T().PollUsage)
				return nil
			}
			question, options, err := core.ParsePoll(ctx.Text)
			if err != nil {
				parts := strings.Split(ctx.Text, "|")
				n := 0
				for _, p := range parts[1:] {
					if strings.TrimSpace(p) != "" {
						n++
					}
				}
				if n > 12 {
					ctx.Reply(core.T().PollTooMany)
				} else if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" {
					ctx.Reply(core.T().PollUsage)
				} else {
					ctx.Reply(core.T().PollTooFew)
				}
				return nil
			}
			msg := ctx.Client.BuildPollCreation(question, options, 1)
			if _, err := ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, msg); err != nil {
				ctx.Reply(core.T().PollFailed)
				return nil
			}
			return nil
		},
	})
}
