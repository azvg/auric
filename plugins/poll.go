package plugins

import (
	"context"
	"errors"
	"strings"
)

func parsePoll(text string) (string, []string, error) {
	parts := strings.Split(text, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) < 3 {
		return "", nil, errors.New("need a question and at least 2 options")
	}
	question := parts[0]
	var options []string
	for _, p := range parts[1:] {
		if p != "" {
			options = append(options, p)
		}
	}
	if question == "" {
		return "", nil, errors.New("poll question is empty")
	}
	if len(options) < 2 {
		return "", nil, errors.New("need at least 2 options")
	}
	if len(options) > 12 {
		return "", nil, errors.New("at most 12 options")
	}
	return question, options, nil
}

func init() {
	Register(&Command{
		Pattern:  "poll",
		Category: "utility",
		Func: func(ctx *Context) error {
			if strings.TrimSpace(ctx.Text) == "" {
				ctx.Reply(T().PollUsage)
				return nil
			}
			question, options, err := parsePoll(ctx.Text)
			if err != nil {
				parts := strings.Split(ctx.Text, "|")
				n := 0
				for _, p := range parts[1:] {
					if strings.TrimSpace(p) != "" {
						n++
					}
				}
				if n > 12 {
					ctx.Reply(T().PollTooMany)
				} else if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" {
					ctx.Reply(T().PollUsage)
				} else {
					ctx.Reply(T().PollTooFew)
				}
				return nil
			}
			msg := ctx.Client.BuildPollCreation(question, options, 1)
			if _, err := ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, msg); err != nil {
				ctx.Reply(T().PollFailed)
				return nil
			}
			return nil
		},
	})
}
