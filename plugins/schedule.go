package plugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func ensureSchedulerTables() error {
	if settingsDB == nil {
		return errors.New("database not initialized")
	}
	if _, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS scheduled_msgs (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		chat_jid TEXT NOT NULL,
		sender  TEXT NOT NULL,
		text    TEXT NOT NULL,
		fire_at INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	_, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS mute_schedules (
		chat_jid TEXT NOT NULL,
		action   TEXT NOT NULL,
		hhmm     TEXT NOT NULL,
		PRIMARY KEY (chat_jid, action)
	)`)
	return err
}

var (
	schedClientMu sync.RWMutex
	schedClient   *whatsmeow.Client
)

func noteSchedulerClient(c *whatsmeow.Client) {
	if c == nil {
		return
	}
	schedClientMu.Lock()
	if schedClient == nil {
		schedClient = c
	}
	schedClientMu.Unlock()
}

func getSchedulerClient() *whatsmeow.Client {
	schedClientMu.RLock()
	defer schedClientMu.RUnlock()
	return schedClient
}

var dailyHHMMRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

func parseDailyHHMM(s string) (hour, min int, err error) {
	m := dailyHHMMRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, errors.New("invalid time, use HH:MM (24h)")
	}
	hour, _ = strconv.Atoi(m[1])
	min, _ = strconv.Atoi(m[2])
	return hour, min, nil
}

func nextDailyOccurrence(hour, min int, now time.Time) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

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

func parseScheduleTarget(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errInvalidDuration
	}
	if strings.HasPrefix(strings.ToLower(s), "tomorrow") {
		rest := strings.TrimSpace(s[len("tomorrow"):])
		h, m, err := parseDailyHHMM(rest)
		if err != nil {
			return time.Time{}, err
		}
		return time.Date(now.Year(), now.Month(), now.Day()+1, h, m, 0, 0, now.Location()), nil
	}
	if h, m, err := parseDailyHHMM(s); err == nil {
		return nextDailyOccurrence(h, m, now), nil
	}
	d, err := parseReminderDuration(s)
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(d), nil
}

func parseScheduleArgs(args []string, now time.Time) (time.Time, string, error) {
	if len(args) >= 3 && strings.ToLower(args[0]) == "tomorrow" {
		if h, m, err := parseDailyHHMM(args[1]); err == nil {
			text := strings.TrimSpace(strings.Join(args[2:], " "))
			if text == "" {
				return time.Time{}, "", errors.New("missing message text")
			}
			return time.Date(now.Year(), now.Month(), now.Day()+1, h, m, 0, 0, now.Location()), text, nil
		}
	}
	if len(args) < 2 {
		return time.Time{}, "", errors.New("usage: .schedule <time> <text>")
	}
	target, err := parseScheduleTarget(args[0], now)
	if err != nil {
		return time.Time{}, "", err
	}
	text := strings.TrimSpace(strings.Join(args[1:], " "))
	if text == "" {
		return time.Time{}, "", errors.New("missing message text")
	}
	return target, text, nil
}

type schedMsg struct {
	ID     int64
	Chat   string
	Sender string
	Text   string
	FireAt time.Time
}

var (
	schedMu     sync.Mutex
	schedTimers = map[int64]*time.Timer{}
	muteTimers  = map[string]*time.Timer{}
)

func saveScheduledMessage(chat types.JID, sender, text string, fireAt time.Time) (int64, error) {
	if err := ensureSchedulerTables(); err != nil {
		return 0, err
	}
	res, err := settingsDB.Exec(
		`INSERT INTO scheduled_msgs (chat_jid, sender, text, fire_at) VALUES (?, ?, ?, ?)`,
		chat.String(), sender, text, fireAt.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func deleteScheduledMessage(id int64) (bool, error) {
	if err := ensureSchedulerTables(); err != nil {
		return false, err
	}
	res, err := settingsDB.Exec(`DELETE FROM scheduled_msgs WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func listScheduledMessages(chatJID string) ([]schedMsg, error) {
	if err := ensureSchedulerTables(); err != nil {
		return nil, err
	}
	rows, err := settingsDB.Query(
		`SELECT id, chat_jid, sender, text, fire_at FROM scheduled_msgs
		 WHERE chat_jid=? ORDER BY fire_at`, chatJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schedMsg
	for rows.Next() {
		var m schedMsg
		var fireAt int64
		if err := rows.Scan(&m.ID, &m.Chat, &m.Sender, &m.Text, &fireAt); err != nil {
			return nil, err
		}
		m.FireAt = time.Unix(fireAt, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func cancelArmedMessage(id int64) {
	schedMu.Lock()
	if t, ok := schedTimers[id]; ok {
		t.Stop()
		delete(schedTimers, id)
	}
	schedMu.Unlock()
}

func armScheduledMessage(id int64, chat types.JID, text string, fireAt time.Time) {
	delay := time.Until(fireAt)
	if delay < 0 {
		delay = 0
	}
	schedMu.Lock()
	if old, ok := schedTimers[id]; ok {
		old.Stop()
	}
	schedTimers[id] = time.AfterFunc(delay, func() { fireScheduledMessage(id, chat, text) })
	schedMu.Unlock()
}

func fireScheduledMessage(id int64, chat types.JID, text string) {
	schedMu.Lock()
	delete(schedTimers, id)
	schedMu.Unlock()

	client := getSchedulerClient()
	if client == nil {
		schedMu.Lock()
		schedTimers[id] = time.AfterFunc(30*time.Second, func() {
			fireScheduledMessage(id, chat, text)
		})
		schedMu.Unlock()
		return
	}
	if _, err := client.SendMessage(context.Background(), chat,
		&waProto.Message{Conversation: proto.String(text)}); err != nil {
		fmt.Fprintf(os.Stderr, "[schedule] send failed for #%d: %v\n", id, err)
		schedMu.Lock()
		schedTimers[id] = time.AfterFunc(time.Minute, func() {
			fireScheduledMessage(id, chat, text)
		})
		schedMu.Unlock()
		return
	}
	_, _ = deleteScheduledMessage(id)
}

func saveMuteSchedule(chatJID, action, hhmm string) error {
	if err := ensureSchedulerTables(); err != nil {
		return err
	}
	_, err := settingsDB.Exec(
		`INSERT INTO mute_schedules (chat_jid, action, hhmm) VALUES (?, ?, ?)
		 ON CONFLICT(chat_jid, action) DO UPDATE SET hhmm=excluded.hhmm`,
		chatJID, action, hhmm)
	return err
}

func deleteMuteSchedule(chatJID, action string) (bool, error) {
	if err := ensureSchedulerTables(); err != nil {
		return false, err
	}
	res, err := settingsDB.Exec(
		`DELETE FROM mute_schedules WHERE chat_jid=? AND action=?`, chatJID, action)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func getMuteSchedules(chatJID string) (map[string]string, error) {
	if err := ensureSchedulerTables(); err != nil {
		return nil, err
	}
	rows, err := settingsDB.Query(
		`SELECT action, hhmm FROM mute_schedules WHERE chat_jid=?`, chatJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var action, hhmm string
		if err := rows.Scan(&action, &hhmm); err != nil {
			return nil, err
		}
		out[action] = hhmm
	}
	return out, rows.Err()
}

func cancelArmedMute(chatJID, action string) {
	schedMu.Lock()
	key := chatJID + "|" + action
	if t, ok := muteTimers[key]; ok {
		t.Stop()
		delete(muteTimers, key)
	}
	schedMu.Unlock()
}

func armMuteSchedule(chat types.JID, action, hhmm string) {
	hour, min, err := parseDailyHHMM(hhmm)
	if err != nil {
		return
	}
	next := nextDailyOccurrence(hour, min, time.Now())
	schedMu.Lock()
	key := chat.String() + "|" + action
	if old, ok := muteTimers[key]; ok {
		old.Stop()
	}
	muteTimers[key] = time.AfterFunc(time.Until(next), func() {
		fireMuteSchedule(chat, action, hhmm)
	})
	schedMu.Unlock()
}

func fireMuteSchedule(chat types.JID, action, hhmm string) {
	client := getSchedulerClient()
	if client == nil {
		schedMu.Lock()
		key := chat.String() + "|" + action
		muteTimers[key] = time.AfterFunc(30*time.Second, func() {
			fireMuteSchedule(chat, action, hhmm)
		})
		schedMu.Unlock()
		return
	}
	armMuteSchedule(chat, action, hhmm)

	announce := action == "mute"
	if err := client.SetGroupAnnounce(context.Background(), chat, announce); err != nil {
		fmt.Fprintf(os.Stderr, "[schedule] scheduled %s failed for %s: %v\n", action, chat.String(), err)
		return
	}
	msg := T().ScheduleMuted
	if !announce {
		msg = T().ScheduleUnmuted
	}
	_, _ = client.SendMessage(context.Background(), chat,
		&waProto.Message{Conversation: proto.String(msg)})
}

func StartSchedulers() {
	if settingsDB == nil {
		return
	}
	if err := ensureSchedulerTables(); err != nil {
		fmt.Fprintf(os.Stderr, "[schedule] cannot restore schedules: %v\n", err)
		return
	}
	now := time.Now()

	rows, err := settingsDB.Query(
		`SELECT id, chat_jid, text, fire_at FROM scheduled_msgs`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[schedule] cannot load scheduled messages: %v\n", err)
	} else {
		for rows.Next() {
			var id int64
			var chatStr, text string
			var fireAt int64
			if err := rows.Scan(&id, &chatStr, &text, &fireAt); err != nil {
				continue
			}
			fireTime := time.Unix(fireAt, 0)
			if now.Sub(fireTime) > 24*time.Hour {
				_, _ = deleteScheduledMessage(id)
				continue
			}
			chat, err := types.ParseJID(chatStr)
			if err != nil {
				continue
			}
			armScheduledMessage(id, chat, text, fireTime)
		}
		rows.Close()
	}

	mrows, err := settingsDB.Query(`SELECT chat_jid, action, hhmm FROM mute_schedules`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[schedule] cannot load mute schedules: %v\n", err)
		return
	}
	defer mrows.Close()
	for mrows.Next() {
		var chatStr, action, hhmm string
		if err := mrows.Scan(&chatStr, &action, &hhmm); err != nil {
			continue
		}
		chat, err := types.ParseJID(chatStr)
		if err != nil {
			continue
		}
		armMuteSchedule(chat, action, hhmm)
	}

	if err := ensureStatusTables(); err == nil {
		restoreScheduledStatus()
	}
}

func init() {
	Register(&Command{
		Pattern:  "schedule",
		Category: "utility",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			target, text, err := parseScheduleArgs(ctx.Args, time.Now())
			if err != nil {
				ctx.Reply(T().ScheduleUsage)
				return nil
			}
			if time.Until(target) > 30*24*time.Hour {
				ctx.Reply(T().TooFarAhead)
				return nil
			}
			if len(text) > 2000 {
				ctx.Reply(T().ScheduleTooLong)
				return nil
			}
			id, err := saveScheduledMessage(ctx.Event.Info.Chat, ctx.Event.Info.Sender.User, text, target)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			armScheduledMessage(id, ctx.Event.Info.Chat, text, target)
			ctx.Reply(fmt.Sprintf(T().ScheduleSet,
				target.Format("2006-01-02 15:04"), text, id))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "schedules",
		Category: "utility",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			list, err := listScheduledMessages(ctx.Event.Info.Chat.String())
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			if len(list) == 0 {
				ctx.Reply(T().ScheduleEmpty)
				return nil
			}
			var sb strings.Builder
			for _, m := range list {
				fmt.Fprintf(&sb, "#%d — %s\n> %s\n", m.ID,
					m.FireAt.Format("2006-01-02 15:04"), m.Text)
			}
			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "delschedule",
		Category: "utility",
		Func: func(ctx *Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(T().DelScheduleUsage)
				return nil
			}
			n, err := strconv.ParseInt(strings.TrimPrefix(ctx.Args[0], "#"), 10, 64)
			if err != nil {
				ctx.Reply(T().DelScheduleUsage)
				return nil
			}
			cancelArmedMessage(n)
			deleted, err := deleteScheduledMessage(n)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			if !deleted {
				ctx.Reply(fmt.Sprintf(T().ScheduleNotFound, n))
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().ScheduleDeleted, n))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "muteat",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			chatJID := ctx.Event.Info.Chat.String()
			if len(ctx.Args) == 0 {
				scheds, err := getMuteSchedules(chatJID)
				if err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				var parts []string
				if v, ok := scheds["mute"]; ok {
					parts = append(parts, fmt.Sprintf(T().MuteAtMuteLine, v))
				}
				if v, ok := scheds["unmute"]; ok {
					parts = append(parts, fmt.Sprintf(T().MuteAtUnmuteLine, v))
				}
				if len(parts) == 0 {
					ctx.Reply(T().MuteAtUsageEmpty)
					return nil
				}
				ctx.Reply(T().MuteScheduleHeader + strings.Join(parts, "\n• "))
				return nil
			}
			if strings.ToLower(ctx.Args[0]) == "off" {
				cancelArmedMute(chatJID, "mute")
				if _, err := deleteMuteSchedule(chatJID, "mute"); err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				ctx.Reply(T().MuteAtRemoved)
				return nil
			}
			h, m, err := parseDailyHHMM(ctx.Args[0])
			if err != nil {
				ctx.Reply(T().MuteAtUsage)
				return nil
			}
			hhmm := fmt.Sprintf("%02d:%02d", h, m)
			if err := saveMuteSchedule(chatJID, "mute", hhmm); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			armMuteSchedule(ctx.Event.Info.Chat, "mute", hhmm)
			ctx.Reply(fmt.Sprintf(T().MuteAtSet, hhmm))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "unmuteat",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			chatJID := ctx.Event.Info.Chat.String()
			if len(ctx.Args) == 0 {
				scheds, err := getMuteSchedules(chatJID)
				if err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				var parts []string
				if v, ok := scheds["mute"]; ok {
					parts = append(parts, fmt.Sprintf(T().MuteAtMuteLine, v))
				}
				if v, ok := scheds["unmute"]; ok {
					parts = append(parts, fmt.Sprintf(T().MuteAtUnmuteLine, v))
				}
				if len(parts) == 0 {
					ctx.Reply(T().UnmuteAtUsageEmpty)
					return nil
				}
				ctx.Reply(T().MuteScheduleHeader + strings.Join(parts, "\n• "))
				return nil
			}
			if strings.ToLower(ctx.Args[0]) == "off" {
				cancelArmedMute(chatJID, "unmute")
				if _, err := deleteMuteSchedule(chatJID, "unmute"); err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				ctx.Reply(T().UnmuteAtRemoved)
				return nil
			}
			h, m, err := parseDailyHHMM(ctx.Args[0])
			if err != nil {
				ctx.Reply(T().UnmuteAtUsage)
				return nil
			}
			hhmm := fmt.Sprintf("%02d:%02d", h, m)
			if err := saveMuteSchedule(chatJID, "unmute", hhmm); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			armMuteSchedule(ctx.Event.Info.Chat, "unmute", hhmm)
			ctx.Reply(fmt.Sprintf(T().UnmuteAtSet, hhmm))
			return nil
		},
	})
}
