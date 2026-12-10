package plugins

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func ensureStatusTables() error {
	if settingsDB == nil {
		return errors.New("database not initialized")
	}
	_, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS scheduled_status (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		sender  TEXT NOT NULL,
		msg     TEXT NOT NULL,
		fire_at INTEGER NOT NULL
	)`)
	return err
}

type schedStatus struct {
	ID     int64
	Sender string
	Msg    string
	FireAt time.Time
}

var (
	statusSchedMu     sync.Mutex
	statusSchedTimers = map[int64]*time.Timer{}
)

func saveScheduledStatus(sender, msgJSON string, fireAt time.Time) (int64, error) {
	if err := ensureStatusTables(); err != nil {
		return 0, err
	}
	res, err := settingsDB.Exec(
		`INSERT INTO scheduled_status (sender, msg, fire_at) VALUES (?, ?, ?)`,
		sender, msgJSON, fireAt.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func deleteScheduledStatus(id int64) (bool, error) {
	if err := ensureStatusTables(); err != nil {
		return false, err
	}
	res, err := settingsDB.Exec(`DELETE FROM scheduled_status WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func deleteAllScheduledStatus() error {
	if err := ensureStatusTables(); err != nil {
		return err
	}
	_, err := settingsDB.Exec(`DELETE FROM scheduled_status`)
	return err
}

func listScheduledStatus() ([]schedStatus, error) {
	if err := ensureStatusTables(); err != nil {
		return nil, err
	}
	rows, err := settingsDB.Query(
		`SELECT id, sender, msg, fire_at FROM scheduled_status ORDER BY fire_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schedStatus
	for rows.Next() {
		var m schedStatus
		var fireAt int64
		if err := rows.Scan(&m.ID, &m.Sender, &m.Msg, &fireAt); err != nil {
			return nil, err
		}
		m.FireAt = time.Unix(fireAt, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func cancelArmedStatus(id int64) {
	statusSchedMu.Lock()
	if t, ok := statusSchedTimers[id]; ok {
		t.Stop()
		delete(statusSchedTimers, id)
	}
	statusSchedMu.Unlock()
}

func armScheduledStatus(id int64, msgJSON string, fireAt time.Time) {
	delay := time.Until(fireAt)
	if delay < 0 {
		delay = 0
	}
	statusSchedMu.Lock()
	if old, ok := statusSchedTimers[id]; ok {
		old.Stop()
	}
	statusSchedTimers[id] = time.AfterFunc(delay, func() { fireScheduledStatus(id, msgJSON) })
	statusSchedMu.Unlock()
}

func fireScheduledStatus(id int64, msgJSON string) {
	statusSchedMu.Lock()
	delete(statusSchedTimers, id)
	statusSchedMu.Unlock()

	client := getSchedulerClient()
	if client == nil {
		statusSchedMu.Lock()
		statusSchedTimers[id] = time.AfterFunc(30*time.Second, func() {
			fireScheduledStatus(id, msgJSON)
		})
		statusSchedMu.Unlock()
		return
	}
	var msg waProto.Message
	if err := protojson.Unmarshal([]byte(msgJSON), &msg); err != nil {
		_, _ = deleteScheduledStatus(id)
		return
	}
	if _, err := client.SendMessage(context.Background(), types.StatusBroadcastJID, &msg); err != nil {
		statusSchedMu.Lock()
		statusSchedTimers[id] = time.AfterFunc(time.Minute, func() {
			fireScheduledStatus(id, msgJSON)
		})
		statusSchedMu.Unlock()
		return
	}
	_, _ = deleteScheduledStatus(id)
}

func restoreScheduledStatus() {
	rows, err := settingsDB.Query(`SELECT id, msg, fire_at FROM scheduled_status`)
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
			_, _ = deleteScheduledStatus(id)
			continue
		}
		armScheduledStatus(id, msgJSON, fireTime)
	}
}

func quotedStatusMessage(ctx *Context) *waProto.Message {
	quoted := quotedMsg(ctx)
	if quoted == nil {
		return nil
	}
	hasContent := quoted.GetImageMessage() != nil ||
		quoted.GetVideoMessage() != nil ||
		quoted.GetConversation() != "" ||
		quoted.GetExtendedTextMessage() != nil
	if !hasContent {
		return nil
	}
	return proto.Clone(quoted).(*waProto.Message)
}

func init() {
	Register(&Command{
		Pattern:  "setstatus",
		IsSudo:   true,
		Category: "tools",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			msg := quotedStatusMessage(ctx)
			if msg == nil {
				ctx.Reply(T().SetStatusUsage)
				return nil
			}
			if _, err := ctx.Client.SendMessage(context.Background(), types.StatusBroadcastJID, msg); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(T().SetStatusSent)
			return nil
		},
	})

	Register(&Command{
		Pattern:  "scstatus",
		IsSudo:   true,
		Category: "tools",
		Func: func(ctx *Context) error {
			noteSchedulerClient(ctx.Client)
			arg := strings.TrimSpace(ctx.Text)
			lower := strings.ToLower(arg)

			if lower == "list" {
				list, err := listScheduledStatus()
				if err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				if len(list) == 0 {
					ctx.Reply(T().ScStatusListEmpty)
					return nil
				}
				var sb strings.Builder
				for _, m := range list {
					var decoded waProto.Message
					label := ""
					if err := protojson.Unmarshal([]byte(m.Msg), &decoded); err == nil {
						label = statusMessageLabel(&decoded)
					}
					fmt.Fprintf(&sb, "#%d — %s\n> %s\n", m.ID,
						m.FireAt.Format("2006-01-02 15:04"), label)
				}
				ctx.Reply(fmt.Sprintf(T().ScStatusList, strings.TrimRight(sb.String(), "\n")))
				return nil
			}

			if strings.HasPrefix(lower, "delete") {
				rest := strings.TrimSpace(arg[len("delete"):])
				if strings.ToLower(rest) == "all" {
					if err := deleteAllScheduledStatus(); err != nil {
						ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
						return nil
					}
					statusSchedMu.Lock()
					for id, t := range statusSchedTimers {
						t.Stop()
						delete(statusSchedTimers, id)
					}
					statusSchedMu.Unlock()
					ctx.Reply(T().ScStatusDeleted)
					return nil
				}
				id, err := strconv.ParseInt(strings.TrimPrefix(rest, "#"), 10, 64)
				if err != nil {
					ctx.Reply(T().ScStatusUsage)
					return nil
				}
				deleted, err := deleteScheduledStatus(id)
				if err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				if !deleted {
					ctx.Reply(T().ScStatusNotFound)
					return nil
				}
				cancelArmedStatus(id)
				ctx.Reply(T().ScStatusDeleted)
				return nil
			}

			msg := quotedStatusMessage(ctx)
			if msg == nil {
				ctx.Reply(T().SetStatusUsage)
				return nil
			}
			target, err := parseScheduleTarget(arg, time.Now())
			if err != nil {
				ctx.Reply(T().ScStatusUsage)
				return nil
			}
			if time.Until(target) > 30*24*time.Hour {
				ctx.Reply(T().TooFarAhead)
				return nil
			}
			encoded, err := protojson.Marshal(msg)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			id, err := saveScheduledStatus(ctx.Event.Info.Sender.User, string(encoded), target)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			armScheduledStatus(id, string(encoded), target)
			ctx.Reply(fmt.Sprintf(T().ScStatusScheduled, target.Format("2006-01-02 15:04"), id))
			return nil
		},
	})
}

func statusMessageLabel(msg *waProto.Message) string {
	if msg.GetImageMessage() != nil {
		if c := msg.GetImageMessage().GetCaption(); c != "" {
			return fmt.Sprintf(T().ScStatusImage, c)
		}
		return T().ScStatusImageOnly
	}
	if msg.GetVideoMessage() != nil {
		if c := msg.GetVideoMessage().GetCaption(); c != "" {
			return fmt.Sprintf(T().ScStatusVideo, c)
		}
		return T().ScStatusVideoOnly
	}
	if t := msg.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	return msg.GetConversation()
}
