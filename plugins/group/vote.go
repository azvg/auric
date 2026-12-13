package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type votePoll struct {
	chat      types.JID
	question  string
	options   []string
	votes     map[string]int
	messageID types.MessageID
}

var (
	voteMu    sync.Mutex
	votePolls = map[string]*votePoll{}
)

func parseVoteNumber(text string, optionCount int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 1 || n > optionCount {
		return 0, false
	}
	return n - 1, true
}

func voteTally(votes map[string]int, optionCount int) []int {
	tally := make([]int, optionCount)
	for _, idx := range votes {
		if idx >= 0 && idx < optionCount {
			tally[idx]++
		}
	}
	return tally
}

func formatVoteResult(question string, options []string, votes map[string]int) string {
	tally := voteTally(votes, len(options))
	total := 0
	for _, n := range tally {
		total += n
	}
	type row struct {
		option string
		count  int
	}
	rows := make([]row, len(options))
	for i, opt := range options {
		rows[i] = row{opt, tally[i]}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].count > rows[j].count })
	var sb strings.Builder
	for i, r := range rows {
		pct := 0
		if total > 0 {
			pct = r.count * 100 / total
		}
		fmt.Fprintf(&sb, core.T().VoteRow, i+1, r.option, r.count, pct)
	}
	return fmt.Sprintf(core.T().VoteResult, question, strings.TrimRight(sb.String(), "\n"), total)
}

func formatVoteOptions(options []string) string {
	var sb strings.Builder
	for i, opt := range options {
		fmt.Fprintf(&sb, "%d. %s\n", i+1, opt)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func handleVoteReply(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	ci := evt.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		return
	}
	chatKey := evt.Info.Chat.String()
	voteMu.Lock()
	p, ok := votePolls[chatKey]
	if !ok {
		voteMu.Unlock()
		return
	}
	if types.MessageID(ci.GetStanzaID()) != p.messageID {
		voteMu.Unlock()
		return
	}
	idx, valid := parseVoteNumber(core.ExtractText(evt), len(p.options))
	if !valid {
		voteMu.Unlock()
		return
	}
	p.votes[evt.Info.Sender.User] = idx
	voteMu.Unlock()
	react := client.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, "✅")
	_, _ = client.SendMessage(context.Background(), evt.Info.Chat, react)
}

func init() {
	core.RegisterModerationHook(handleVoteReply)

	core.Register(&core.Command{
		Pattern:  "vote",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *core.Context) error {
			if strings.TrimSpace(ctx.Text) == "" {
				ctx.Reply(core.T().VoteUsage)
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
				if n > 8 {
					ctx.Reply(core.T().VoteTooMany)
				} else if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" {
					ctx.Reply(core.T().VoteUsage)
				} else {
					ctx.Reply(core.T().VoteTooFew)
				}
				return nil
			}
			if len(options) > 8 {
				ctx.Reply(core.T().VoteTooMany)
				return nil
			}
			text := fmt.Sprintf(core.T().VoteStarted, question, formatVoteOptions(options))
			resp, _ := ctx.Reply(text)
			voteMu.Lock()
			votePolls[ctx.Event.Info.Chat.String()] = &votePoll{
				chat:      ctx.Event.Info.Chat,
				question:  question,
				options:   options,
				votes:     map[string]int{},
				messageID: resp.ID,
			}
			voteMu.Unlock()
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "voteresult",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *core.Context) error {
			voteMu.Lock()
			p, ok := votePolls[ctx.Event.Info.Chat.String()]
			if !ok {
				voteMu.Unlock()
				ctx.Reply(core.T().VoteNoActive)
				return nil
			}
			question, options := p.question, p.options
			votes := make(map[string]int, len(p.votes))
			for user, idx := range p.votes {
				votes[user] = idx
			}
			voteMu.Unlock()
			ctx.Reply(formatVoteResult(question, options, votes))
			return nil
		},
	})
}
