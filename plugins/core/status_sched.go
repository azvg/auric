package core

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protojson"
)

func EnsureStatusTables() error {
	if SettingsDB == nil {
		return errors.New("database not initialized")
	}
	_, err := SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS scheduled_status (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		sender  TEXT NOT NULL,
		msg     TEXT NOT NULL,
		fire_at INTEGER NOT NULL
	)`)
	return err
}

type SchedStatus struct {
	ID     int64
	Sender string
	Msg    string
	FireAt time.Time
}

var (
	StatusSchedMu     sync.Mutex
	StatusSchedTimers = map[int64]*time.Timer{}
)

func SaveScheduledStatus(sender, msgJSON string, fireAt time.Time) (int64, error) {
	if err := EnsureStatusTables(); err != nil {
		return 0, err
	}
	res, err := SettingsDB.Exec(
		`INSERT INTO scheduled_status (sender, msg, fire_at) VALUES (?, ?, ?)`,
		sender, msgJSON, fireAt.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func DeleteScheduledStatus(id int64) (bool, error) {
	if err := EnsureStatusTables(); err != nil {
		return false, err
	}
	res, err := SettingsDB.Exec(`DELETE FROM scheduled_status WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func DeleteAllScheduledStatus() error {
	if err := EnsureStatusTables(); err != nil {
		return err
	}
	_, err := SettingsDB.Exec(`DELETE FROM scheduled_status`)
	return err
}

func ListScheduledStatus() ([]SchedStatus, error) {
	if err := EnsureStatusTables(); err != nil {
		return nil, err
	}
	rows, err := SettingsDB.Query(
		`SELECT id, sender, msg, fire_at FROM scheduled_status ORDER BY fire_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SchedStatus
	for rows.Next() {
		var m SchedStatus
		var fireAt int64
		if err := rows.Scan(&m.ID, &m.Sender, &m.Msg, &fireAt); err != nil {
			return nil, err
		}
		m.FireAt = time.Unix(fireAt, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func CancelArmedStatus(id int64) {
	StatusSchedMu.Lock()
	if t, ok := StatusSchedTimers[id]; ok {
		t.Stop()
		delete(StatusSchedTimers, id)
	}
	StatusSchedMu.Unlock()
}

func ArmScheduledStatus(id int64, msgJSON string, fireAt time.Time) {
	delay := time.Until(fireAt)
	if delay < 0 {
		delay = 0
	}
	StatusSchedMu.Lock()
	if old, ok := StatusSchedTimers[id]; ok {
		old.Stop()
	}
	StatusSchedTimers[id] = time.AfterFunc(delay, func() { FireScheduledStatus(id, msgJSON) })
	StatusSchedMu.Unlock()
}

func FireScheduledStatus(id int64, msgJSON string) {
	StatusSchedMu.Lock()
	delete(StatusSchedTimers, id)
	StatusSchedMu.Unlock()

	client := GetSchedulerClient()
	if client == nil {
		StatusSchedMu.Lock()
		StatusSchedTimers[id] = time.AfterFunc(30*time.Second, func() {
			FireScheduledStatus(id, msgJSON)
		})
		StatusSchedMu.Unlock()
		return
	}
	var msg waProto.Message
	if err := protojson.Unmarshal([]byte(msgJSON), &msg); err != nil {
		_, _ = DeleteScheduledStatus(id)
		return
	}
	if _, err := client.SendMessage(context.Background(), types.StatusBroadcastJID, &msg); err != nil {
		StatusSchedMu.Lock()
		StatusSchedTimers[id] = time.AfterFunc(time.Minute, func() {
			FireScheduledStatus(id, msgJSON)
		})
		StatusSchedMu.Unlock()
		return
	}
	_, _ = DeleteScheduledStatus(id)
}

func RestoreScheduledStatus() {
	rows, err := SettingsDB.Query(`SELECT id, msg, fire_at FROM scheduled_status`)
	if err != nil {
		return
	}
	defer rows.Close()
	now := time.Now()
	for rows.Next() {
		var id int64
		var msgJSON string
		var fireAt int64
		if err := rows.Scan(&id, &msgJSON, &fireAt); err != nil {
			continue
		}
		fireTime := time.Unix(fireAt, 0)
		if now.Sub(fireTime) > 24*time.Hour {
			_, _ = DeleteScheduledStatus(id)
			continue
		}
		ArmScheduledStatus(id, msgJSON, fireTime)
	}
}

var (
	schedClientMu sync.RWMutex
	schedClient   *whatsmeow.Client
)

func NoteSchedulerClient(c *whatsmeow.Client) {
	if c == nil {
		return
	}
	schedClientMu.Lock()
	if schedClient == nil {
		schedClient = c
	}
	schedClientMu.Unlock()
}

func GetSchedulerClient() *whatsmeow.Client {
	schedClientMu.RLock()
	defer schedClientMu.RUnlock()
	return schedClient
}

var dailyHHMMRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

var errInvalidDuration = errors.New("invalid duration")

func ParseDailyHHMM(s string) (hour, min int, err error) {
	m := dailyHHMMRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, errors.New("invalid time, use HH:MM (24h)")
	}
	hour, _ = strconv.Atoi(m[1])
	min, _ = strconv.Atoi(m[2])
	return hour, min, nil
}

func ParseReminderDuration(s string) (time.Duration, error) {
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

func NextDailyOccurrence(hour, min int, now time.Time) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

func ParseScheduleTarget(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errInvalidDuration
	}
	if strings.HasPrefix(strings.ToLower(s), "tomorrow") {
		rest := strings.TrimSpace(s[len("tomorrow"):])
		h, m, err := ParseDailyHHMM(rest)
		if err != nil {
			return time.Time{}, err
		}
		return time.Date(now.Year(), now.Month(), now.Day()+1, h, m, 0, 0, now.Location()), nil
	}
	if h, m, err := ParseDailyHHMM(s); err == nil {
		return NextDailyOccurrence(h, m, now), nil
	}
	d, err := ParseReminderDuration(s)
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(d), nil
}
