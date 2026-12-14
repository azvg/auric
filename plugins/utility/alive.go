package utility

import (
	"auric/plugins/core"
	"fmt"
	"strings"
	"sync"
)

var aliveTableOnce sync.Once

func ensureAliveTable() {
	aliveTableOnce.Do(func() {
		if core.SettingsDB != nil {
			core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS alive_message (
				id INTEGER PRIMARY KEY,
				message TEXT
			)`)
		}
	})
}

func getAliveMessage() string {
	ensureAliveTable()
	if core.SettingsDB == nil {
		return ""
	}
	var msg string
	core.SettingsDB.QueryRow(`SELECT message FROM alive_message WHERE id = 1`).Scan(&msg)
	return msg
}

func setAliveMessage(msg string) {
	ensureAliveTable()
	if core.SettingsDB == nil {
		return
	}
	core.SettingsDB.Exec(
		`INSERT INTO alive_message (id, message) VALUES (1, ?)
		 ON CONFLICT(id) DO UPDATE SET message = excluded.message`, msg)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "alive",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			isSudo, isOwner := core.IsSenderSudoOrOwner(ctx.Event)
			text := strings.TrimSpace(ctx.Text)
			if text != "" && (isSudo || isOwner) {
				if text == "get" {
					stored := getAliveMessage()
					if stored == "" {
						stored = core.T().AliveDefault
					}
					ctx.Reply(stored)
					return nil
				}
				setAliveMessage(text)
			}
			msg := getAliveMessage()
			if msg == "" {
				ctx.Reply(fmt.Sprintf(core.T().AliveDefault, core.FormatUptime()))
				return nil
			}
			ctx.Reply(strings.ReplaceAll(msg, "#uptime", core.FormatUptime()))
			return nil
		},
	})
}
