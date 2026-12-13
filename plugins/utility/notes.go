package utility

import (
	"auric/plugins/core"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

var notesTableOnce sync.Once
var notesTableErr error

func ensureNotesTable() error {
	notesTableOnce.Do(func() {
		if core.SettingsDB == nil {
			notesTableErr = errors.New("database not initialized")
			return
		}
		_, notesTableErr = core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS notes (
			chat_jid TEXT,
			name     TEXT,
			text     TEXT,
			updated  INTEGER,
			PRIMARY KEY (chat_jid, name)
		)`)
	})
	return notesTableErr
}

var noteNameRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validNoteName(name string) bool {
	return noteNameRe.MatchString(strings.ToLower(name))
}

type noteEntry struct {
	Name    string
	Text    string
	Updated time.Time
}

func saveNote(chatJID, name, text string) error {
	if err := ensureNotesTable(); err != nil {
		return err
	}
	_, err := core.SettingsDB.Exec(
		`INSERT INTO notes (chat_jid, name, text, updated) VALUES (?, ?, ?, ?)
		 ON CONFLICT(chat_jid, name) DO UPDATE SET text=excluded.text, updated=excluded.updated`,
		chatJID, strings.ToLower(name), text, time.Now().Unix(),
	)
	return err
}

func getNote(chatJID, name string) (string, bool, error) {
	if err := ensureNotesTable(); err != nil {
		return "", false, err
	}
	var text string
	err := core.SettingsDB.QueryRow(
		`SELECT text FROM notes WHERE chat_jid=? AND name=?`,
		chatJID, strings.ToLower(name),
	).Scan(&text)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return text, true, nil
}

func listNotes(chatJID string) ([]noteEntry, error) {
	if err := ensureNotesTable(); err != nil {
		return nil, err
	}
	rows, err := core.SettingsDB.Query(
		`SELECT name, text, updated FROM notes WHERE chat_jid=? ORDER BY name`,
		chatJID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []noteEntry
	for rows.Next() {
		var e noteEntry
		var updated int64
		if err := rows.Scan(&e.Name, &e.Text, &updated); err != nil {
			return nil, err
		}
		e.Updated = time.Unix(updated, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

func deleteNote(chatJID, name string) (bool, error) {
	if err := ensureNotesTable(); err != nil {
		return false, err
	}
	res, err := core.SettingsDB.Exec(
		`DELETE FROM notes WHERE chat_jid=? AND name=?`,
		chatJID, strings.ToLower(name),
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func init() {
	core.Register(&core.Command{
		Pattern:  "note",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			if len(ctx.Args) == 0 {
				ctx.Reply(core.T().NoteUsage)
				return nil
			}
			if strings.ToLower(ctx.Args[0]) == "save" {
				if len(ctx.Args) < 3 {
					ctx.Reply(core.T().NoteSaveUsage)
					return nil
				}
				name := ctx.Args[1]
				if !validNoteName(name) {
					ctx.Reply(core.T().NoteBadName)
					return nil
				}
				text := strings.TrimSpace(strings.Join(ctx.Args[2:], " "))
				if text == "" || len(text) > 2000 {
					ctx.Reply(core.T().NoteSaveUsage)
					return nil
				}
				if err := saveNote(chatJID, name, text); err != nil {
					ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
					return nil
				}
				ctx.Reply(fmt.Sprintf(core.T().NoteSaved, strings.ToLower(name)))
				return nil
			}
			name := ctx.Args[0]
			text, ok, err := getNote(chatJID, name)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if !ok {
				ctx.Reply(fmt.Sprintf(core.T().NoteNotFound, name))
				return nil
			}
			ctx.Reply(text)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "notes",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			entries, err := listNotes(ctx.Event.Info.Chat.String())
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if len(entries) == 0 {
				ctx.Reply(core.T().NoteEmpty)
				return nil
			}
			var sb strings.Builder
			for _, e := range entries {
				preview := e.Text
				if len(preview) > 60 {
					preview = preview[:57] + "..."
				}
				fmt.Fprintf(&sb, "• %s — %s\n", e.Name, preview)
			}
			ctx.Reply(fmt.Sprintf(core.T().NoteList, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "delnote",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(core.T().NoteUsage)
				return nil
			}
			deleted, err := deleteNote(ctx.Event.Info.Chat.String(), ctx.Args[0])
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if !deleted {
				ctx.Reply(fmt.Sprintf(core.T().NoteNotFound, ctx.Args[0]))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().NoteDeleted, strings.ToLower(ctx.Args[0])))
			return nil
		},
	})
}
