package plugins

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var errInvalidDuration = errors.New("invalid duration")

func parseReminderDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, errInvalidDuration
	}
	if d, err := time.ParseDuration(s); err == nil {
		if d <= 0 {
			return 0, errInvalidDuration
		}
		return d, nil
	}
	m := regexp.MustCompile(`^(\d+)d(.*)$`).FindStringSubmatch(s)
	if m == nil {
		return 0, errInvalidDuration
	}
	days, _ := strconv.Atoi(m[1])
	total := time.Duration(days) * 24 * time.Hour
	if m[2] != "" {
		rest, err := time.ParseDuration(m[2])
		if err != nil || rest < 0 {
			return 0, errInvalidDuration
		}
		total += rest
	}
	if total <= 0 {
		return 0, errInvalidDuration
	}
	return total, nil
}

func formatReminderDuration(d time.Duration) string {
	if d >= 24*time.Hour {
		days := int(d.Hours()) / 24
		rest := d - time.Duration(days)*24*time.Hour
		if rest == 0 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd %s", days, formatReminderDuration(rest))
	}
	if d >= time.Hour {
		h := int(d.Hours())
		rest := d - time.Duration(h)*time.Hour
		if rest == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh %dm", h, int(rest.Minutes()))
	}
	if d >= time.Minute {
		m := int(d.Minutes())
		rest := d - time.Duration(m)*time.Minute
		if rest == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm %ds", m, int(rest.Seconds()))
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

type reminder struct {
	id     int
	chat   types.JID
	text   string
	fireAt time.Time
	timer  *time.Timer
	client *whatsmeow.Client
}

var (
	remindMu        sync.Mutex
	remindersByChat = map[string][]*reminder{}
	remindNextID    = 1
)

func chatKey(jid types.JID) string {
	return jid.String()
}

func addReminder(client *whatsmeow.Client, chat types.JID, after time.Duration, text string) *reminder {
	remindMu.Lock()
	defer remindMu.Unlock()
	r := &reminder{
		id:     remindNextID,
		chat:   chat,
		text:   text,
		fireAt: time.Now().Add(after),
		client: client,
	}
	remindNextID++
	key := chatKey(chat)
	remindersByChat[key] = append(remindersByChat[key], r)
	r.timer = time.AfterFunc(after, func() { fireReminder(r) })
	return r
}

func fireReminder(r *reminder) {
	remindMu.Lock()
	list := remindersByChat[chatKey(r.chat)]
	for i, item := range list {
		if item == r {
			remindersByChat[chatKey(r.chat)] = append(list[:i], list[i+1:]...)
			break
		}
	}
	remindMu.Unlock()
	_, _ = r.client.SendMessage(context.Background(), r.chat,
		&waProto.Message{Conversation: proto.String(fmt.Sprintf(T().RemindFired, r.text))})
}

func listReminders(chat types.JID) []*reminder {
	remindMu.Lock()
	defer remindMu.Unlock()
	out := make([]*reminder, len(remindersByChat[chatKey(chat)]))
	copy(out, remindersByChat[chatKey(chat)])
	sort.Slice(out, func(i, j int) bool { return out[i].fireAt.Before(out[j].fireAt) })
	return out
}

func cancelReminder(chat types.JID, id int) bool {
	remindMu.Lock()
	defer remindMu.Unlock()
	key := chatKey(chat)
	list := remindersByChat[key]
	for i, r := range list {
		if r.id == id {
			r.timer.Stop()
			remindersByChat[key] = append(list[:i], list[i+1:]...)
			return true
		}
	}
	return false
}

func init() {
	Register(&Command{
		Pattern:  "remind",
		Category: "utility",
		Func: func(ctx *Context) error {
			if len(ctx.Args) < 2 {
				ctx.Reply(T().RemindUsage)
				return nil
			}
			d, err := parseReminderDuration(ctx.Args[0])
			if err != nil || d > 30*24*time.Hour {
				ctx.Reply(T().RemindBadDuration)
				return nil
			}
			text := strings.TrimSpace(strings.Join(ctx.Args[1:], " "))
			if text == "" {
				ctx.Reply(T().RemindUsage)
				return nil
			}
			r := addReminder(ctx.Client, ctx.Event.Info.Chat, d, text)
			ctx.Reply(fmt.Sprintf(T().RemindSet, formatReminderDuration(d), text) +
				fmt.Sprintf("\n> #%d", r.id))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "reminders",
		Category: "utility",
		Func: func(ctx *Context) error {
			list := listReminders(ctx.Event.Info.Chat)
			if len(list) == 0 {
				ctx.Reply(T().RemindListEmpty)
				return nil
			}
			var sb strings.Builder
			for _, r := range list {
				remaining := time.Until(r.fireAt)
				if remaining < 0 {
					remaining = 0
				}
				fmt.Fprintf(&sb, "#%d — in %s\n> %s\n", r.id, formatReminderDuration(remaining), r.text)
			}
			ctx.Reply(fmt.Sprintf(T().RemindList, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "delremind",
		Category: "utility",
		Func: func(ctx *Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(T().RemindDelUsage)
				return nil
			}
			n, err := strconv.Atoi(strings.TrimPrefix(ctx.Args[0], "#"))
			if err != nil {
				ctx.Reply(T().RemindDelUsage)
				return nil
			}
			if cancelReminder(ctx.Event.Info.Chat, n) {
				ctx.Reply(fmt.Sprintf(T().RemindDelOK, n))
			} else {
				ctx.Reply(fmt.Sprintf(T().RemindDelNotFound, n))
			}
			return nil
		},
	})
}
