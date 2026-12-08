package plugins

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)


func ensureAllowTables() error {
	if settingsDB == nil {
		return errors.New("database not initialized")
	}
	if _, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS allowed_users (
		phone TEXT PRIMARY KEY
	)`); err != nil {
		return err
	}
	_, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS group_toggles (
		chat_jid TEXT NOT NULL,
		command  TEXT NOT NULL,
		PRIMARY KEY (chat_jid, command)
	)`)
	return err
}

var allowDeniedCommands = map[string]bool{
	"setvar":   true,
	"setsudo":  true,
	"plugin":   true,
	"update":   true,
	"getvar":   true,
	"allow":    true,
	"disallow": true,
}

func isAllowDenied(command string) bool {
	return allowDeniedCommands[strings.ToLower(command)]
}

func normalizePhone(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func validAllowedPhone(phone string) bool {
	return len(phone) >= 5 && len(phone) <= 15
}

const allowCacheTTL = 60 * time.Second

var (
	allowMu      sync.RWMutex
	allowSet     map[string]bool
	allowSetAt   time.Time
	allowSetInit bool
)

func loadAllowedSet() map[string]bool {
	set := map[string]bool{}
	if err := ensureAllowTables(); err != nil {
		return set
	}
	rows, err := settingsDB.Query(`SELECT phone FROM allowed_users`)
	if err != nil {
		return set
	}
	defer rows.Close()
	for rows.Next() {
		var phone string
		if err := rows.Scan(&phone); err == nil {
			set[phone] = true
		}
	}
	return set
}

func isUserAllowed(phone string) bool {
	phone = normalizePhone(phone)
	if phone == "" {
		return false
	}
	allowMu.RLock()
	if allowSetInit && time.Since(allowSetAt) < allowCacheTTL {
		ok := allowSet[phone]
		allowMu.RUnlock()
		return ok
	}
	allowMu.RUnlock()

	allowMu.Lock()
	defer allowMu.Unlock()
	if allowSetInit && time.Since(allowSetAt) < allowCacheTTL {
		return allowSet[phone]
	}
	allowSet = loadAllowedSet()
	allowSetAt = time.Now()
	allowSetInit = true
	return allowSet[phone]
}

func invalidateAllowedCache() {
	allowMu.Lock()
	allowSetInit = false
	allowMu.Unlock()
}

func allowUser(phone string) error {
	if err := ensureAllowTables(); err != nil {
		return err
	}
	_, err := settingsDB.Exec(
		`INSERT INTO allowed_users (phone) VALUES (?)
		 ON CONFLICT(phone) DO NOTHING`, phone)
	if err != nil {
		return err
	}
	invalidateAllowedCache()
	return nil
}

func disallowUser(phone string) (bool, error) {
	if err := ensureAllowTables(); err != nil {
		return false, err
	}
	res, err := settingsDB.Exec(`DELETE FROM allowed_users WHERE phone=?`, phone)
	if err != nil {
		return false, err
	}
	invalidateAllowedCache()
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func listAllowedUsers() []string {
	set := loadAllowedSet()
	out := make([]string, 0, len(set))
	for phone := range set {
		out = append(out, phone)
	}
	sort.Strings(out)
	return out
}

var (
	toggleMu   sync.RWMutex
	toggleSets = map[string]map[string]bool{}
	toggleAt   = map[string]time.Time{}
)

func loadToggleSet(chatJID string) map[string]bool {
	set := map[string]bool{}
	if err := ensureAllowTables(); err != nil {
		return set
	}
	rows, err := settingsDB.Query(
		`SELECT command FROM group_toggles WHERE chat_jid=?`, chatJID)
	if err != nil {
		return set
	}
	defer rows.Close()
	for rows.Next() {
		var cmd string
		if err := rows.Scan(&cmd); err == nil {
			set[cmd] = true
		}
	}
	return set
}

func isCommandToggledOff(chatJID, command string) bool {
	command = strings.ToLower(command)
	toggleMu.RLock()
	if at, ok := toggleAt[chatJID]; ok && time.Since(at) < allowCacheTTL {
		off := toggleSets[chatJID][command]
		toggleMu.RUnlock()
		return off
	}
	toggleMu.RUnlock()

	toggleMu.Lock()
	defer toggleMu.Unlock()
	if at, ok := toggleAt[chatJID]; ok && time.Since(at) < allowCacheTTL {
		return toggleSets[chatJID][command]
	}
	toggleSets[chatJID] = loadToggleSet(chatJID)
	toggleAt[chatJID] = time.Now()
	return toggleSets[chatJID][command]
}

func invalidateToggleCache(chatJID string) {
	toggleMu.Lock()
	delete(toggleAt, chatJID)
	delete(toggleSets, chatJID)
	toggleMu.Unlock()
}

func setGroupToggle(chatJID, command string, off bool) error {
	command = strings.ToLower(command)
	if command == "tog" {
		return errors.New("the tog command cannot be toggled")
	}
	if err := ensureAllowTables(); err != nil {
		return err
	}
	if off {
		_, err := settingsDB.Exec(
			`INSERT INTO group_toggles (chat_jid, command) VALUES (?, ?)
			 ON CONFLICT(chat_jid, command) DO NOTHING`, chatJID, command)
		if err != nil {
			return err
		}
	} else {
		if _, err := settingsDB.Exec(
			`DELETE FROM group_toggles WHERE chat_jid=? AND command=?`,
			chatJID, command); err != nil {
			return err
		}
	}
	invalidateToggleCache(chatJID)
	return nil
}

func listGroupToggles(chatJID string) []string {
	set := loadToggleSet(chatJID)
	out := make([]string, 0, len(set))
	for cmd := range set {
		out = append(out, cmd)
	}
	sort.Strings(out)
	return out
}

const toggleOffReply = "That command is disabled in this group."

func init() {
	Register(&Command{
		Pattern:  "allow",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply("Usage: .allow <number>\nAdds a user to the allow-list. Allowed users can run sudo commands in public mode, except setvar, setsudo, plugin, update, getvar, allow and disallow.")
				return nil
			}
			phone := normalizePhone(ctx.Args[0])
			if !validAllowedPhone(phone) {
				ctx.Reply("Give a valid phone number, e.g. .allow 923001234567")
				return nil
			}
			if err := allowUser(phone); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf("✅ %s is now allowed to use sudo commands (except setvar, setsudo, plugin, update, getvar, allow, disallow).", phone))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "disallow",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply("Usage: .disallow <number>")
				return nil
			}
			phone := normalizePhone(ctx.Args[0])
			removed, err := disallowUser(phone)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			if !removed {
				ctx.Reply(fmt.Sprintf("%s was not on the allow-list.", phone))
				return nil
			}
			ctx.Reply(fmt.Sprintf("✅ %s was removed from the allow-list.", phone))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "allowed",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			users := listAllowedUsers()
			if len(users) == 0 {
				ctx.Reply("The allow-list is empty. Use .allow <number> to add someone.")
				return nil
			}
			var sb strings.Builder
			sb.WriteString("Allowed users:\n")
			for i, u := range users {
				fmt.Fprintf(&sb, "%d. %s\n", i+1, u)
			}
			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "tog",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			chatJID := ctx.Event.Info.Chat.String()
			if len(ctx.Args) == 0 {
				off := listGroupToggles(chatJID)
				if len(off) == 0 {
					ctx.Reply("Usage: .tog <command> on|off\nNo commands are switched off in this group.")
					return nil
				}
				ctx.Reply("Commands switched off in this group:\n• " + strings.Join(off, "\n• "))
				return nil
			}
			name := strings.ToLower(ctx.Args[0])
			cmd := findCommand(name)
			if cmd == nil {
				ctx.Reply(fmt.Sprintf("Unknown command: %s", name))
				return nil
			}
			if len(ctx.Args) < 2 {
				ctx.Reply(fmt.Sprintf("Usage: .tog %s on|off", cmd.Pattern))
				return nil
			}
			switch strings.ToLower(ctx.Args[1]) {
			case "off":
				if err := setGroupToggle(chatJID, cmd.Pattern, true); err != nil {
					ctx.Reply(err.Error())
					return nil
				}
				ctx.Reply(fmt.Sprintf("🔕 .%s is now off in this group.", cmd.Pattern))
			case "on":
				if err := setGroupToggle(chatJID, cmd.Pattern, false); err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				ctx.Reply(fmt.Sprintf("🔔 .%s is now on in this group.", cmd.Pattern))
			default:
				ctx.Reply(fmt.Sprintf("Usage: .tog %s on|off", cmd.Pattern))
			}
			return nil
		},
	})
}
