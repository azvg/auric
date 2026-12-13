package owner

import (
	"auric/plugins/core"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var customCmdTableOnce sync.Once
var customCmdTableErr error

func ensureCustomCmdTable() error {
	customCmdTableOnce.Do(func() {
		if core.SettingsDB == nil {
			customCmdTableErr = errors.New("database not initialized")
			return
		}
		_, customCmdTableErr = core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS custom_commands (
			chat_jid TEXT,
			name     TEXT,
			text     TEXT,
			updated  INTEGER,
			PRIMARY KEY (chat_jid, name)
		)`)
	})
	return customCmdTableErr
}

var customCmdNameRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validCustomCmdName(name string) bool {
	return customCmdNameRe.MatchString(strings.ToLower(name))
}

func customCmdShadowed(name string) bool {
	if core.FindCommand(strings.ToLower(name)) != nil {
		return true
	}
	return core.CategoryMenu(strings.ToLower(name)) != ""
}

func saveCustomCmd(chatJID, name, text string) error {
	if err := ensureCustomCmdTable(); err != nil {
		return err
	}
	_, err := core.SettingsDB.Exec(
		`INSERT INTO custom_commands (chat_jid, name, text, updated) VALUES (?, ?, ?, ?)
		 ON CONFLICT(chat_jid, name) DO UPDATE SET text=excluded.text, updated=excluded.updated`,
		chatJID, strings.ToLower(name), text, time.Now().Unix(),
	)
	return err
}

func getCustomCmd(chatJID, name string) (string, bool, error) {
	if err := ensureCustomCmdTable(); err != nil {
		return "", false, err
	}
	var text string
	err := core.SettingsDB.QueryRow(
		`SELECT text FROM custom_commands WHERE chat_jid=? AND name=?`,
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

func listCustomCmds(chatJID string) ([]string, error) {
	if err := ensureCustomCmdTable(); err != nil {
		return nil, err
	}
	rows, err := core.SettingsDB.Query(
		`SELECT name FROM custom_commands WHERE chat_jid=? ORDER BY name`, chatJID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func deleteCustomCmd(chatJID, name string) (bool, error) {
	if err := ensureCustomCmdTable(); err != nil {
		return false, err
	}
	res, err := core.SettingsDB.Exec(
		`DELETE FROM custom_commands WHERE chat_jid=? AND name=?`,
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

func renderCustomCmdText(text, senderName, senderUser string) string {
	name := strings.TrimSpace(senderName)
	if name == "" {
		name = senderUser
	}
	return strings.ReplaceAll(text, "{sender}", name)
}

func handleCustomCmd(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	if evt.Info.Chat.Server == types.GroupServer && core.BotSettings.IsGCDisabled() {
		return
	}
	if core.BotSettings.GetMode() == core.ModePrivate && !core.BotSettings.IsSudo(evt.Info.Sender.User) {
		return
	}
	text := core.ExtractText(evt)
	if text == "" {
		return
	}
	_, name, _, ok := core.ParseCommand(text, core.BotSettings.GetPrefixes())
	if !ok || name == "" {
		return
	}
	if core.FindCommand(name) != nil || core.CategoryMenu(name) != "" {
		return
	}
	reply, found, err := getCustomCmd(evt.Info.Chat.String(), name)
	if err != nil || !found {
		return
	}
	senderName := evt.Info.PushName
	rendered := renderCustomCmdText(reply, senderName, evt.Info.Sender.User)
	_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
		&waProto.Message{Conversation: proto.String(rendered)})
}

func init() {
	core.RegisterModerationHook(handleCustomCmd)

	core.Register(&core.Command{
		Pattern:  "setcmd",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) < 2 {
				ctx.Reply(core.T().CustomCmdUsage)
				return nil
			}
			name := ctx.Args[0]
			if !validCustomCmdName(name) {
				ctx.Reply(core.T().CustomCmdBadName)
				return nil
			}
			if customCmdShadowed(name) {
				ctx.Reply(fmt.Sprintf(core.T().CustomCmdShadow, strings.ToLower(name)))
				return nil
			}
			rest := strings.TrimSpace(ctx.Text)
			idx := strings.Index(rest, " ")
			if idx < 0 {
				ctx.Reply(core.T().CustomCmdUsage)
				return nil
			}
			replyText := strings.TrimSpace(rest[idx+1:])
			if replyText == "" || len(replyText) > 2000 {
				ctx.Reply(core.T().CustomCmdUsage)
				return nil
			}
			if err := saveCustomCmd(ctx.Event.Info.Chat.String(), name, replyText); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CustomCmdSaved, strings.ToLower(name)))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "getcmd",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(core.T().CustomCmdGetUsage)
				return nil
			}
			text, ok, err := getCustomCmd(ctx.Event.Info.Chat.String(), ctx.Args[0])
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if !ok {
				ctx.Reply(fmt.Sprintf(core.T().CustomCmdNotFound, ctx.Args[0]))
				return nil
			}
			ctx.Reply(text)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "delcmd",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(core.T().CustomCmdGetUsage)
				return nil
			}
			deleted, err := deleteCustomCmd(ctx.Event.Info.Chat.String(), ctx.Args[0])
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if !deleted {
				ctx.Reply(fmt.Sprintf(core.T().CustomCmdNotFound, ctx.Args[0]))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CustomCmdDeleted, strings.ToLower(ctx.Args[0])))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "cmds",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			names, err := listCustomCmds(ctx.Event.Info.Chat.String())
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if len(names) == 0 {
				ctx.Reply(core.T().CustomCmdListEmpty)
				return nil
			}
			var sb strings.Builder
			for _, n := range names {
				fmt.Fprintf(&sb, "• %s\n", n)
			}
			ctx.Reply(fmt.Sprintf(core.T().CustomCmdList, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})
}
