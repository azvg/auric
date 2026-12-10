package plugins

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

func ensureNRTables() error {
	if settingsDB == nil {
		return errors.New("database not initialized")
	}
	_, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS nr_allowed (
		uid  TEXT PRIMARY KEY,
		cmds TEXT NOT NULL
	)`)
	return err
}

var nrWordRe = regexp.MustCompile(`\b\w+\b`)

func parseNRCommands(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range nrWordRe.FindAllString(strings.ToLower(s), -1) {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

func nrGetAllowed(uid string) []string {
	if err := ensureNRTables(); err != nil {
		return nil
	}
	var cmds string
	if err := settingsDB.QueryRow(
		`SELECT cmds FROM nr_allowed WHERE uid=?`, uid).Scan(&cmds); err != nil {
		return nil
	}
	if cmds == "" {
		return nil
	}
	return strings.Split(cmds, ",")
}

func nrSetAllowed(uid string, cmds []string) error {
	if err := ensureNRTables(); err != nil {
		return err
	}
	if len(cmds) == 0 {
		_, err := settingsDB.Exec(`DELETE FROM nr_allowed WHERE uid=?`, uid)
		return err
	}
	_, err := settingsDB.Exec(
		`INSERT INTO nr_allowed (uid, cmds) VALUES (?, ?)
		 ON CONFLICT(uid) DO UPDATE SET cmds=excluded.cmds`, uid, strings.Join(cmds, ","))
	return err
}

func nrAddCommands(uid string, wanted []string) (added, duplicates, invalid []string, err error) {
	existing := nrGetAllowed(uid)
	have := map[string]bool{}
	for _, c := range existing {
		have[c] = true
	}
	for _, cmd := range wanted {
		if _, ok := registryMap[cmd]; !ok || isAllowDenied(cmd) || cmd == "zushi" || cmd == "yami" || cmd == "ope" {
			invalid = append(invalid, cmd)
			continue
		}
		if have[cmd] {
			duplicates = append(duplicates, cmd)
			continue
		}
		have[cmd] = true
		added = append(added, cmd)
	}
	if len(added) == 0 {
		return added, duplicates, invalid, nil
	}
	merged := append(append([]string{}, existing...), added...)
	sort.Strings(merged)
	if err := nrSetAllowed(uid, merged); err != nil {
		return nil, nil, nil, err
	}
	return added, duplicates, invalid, nil
}

func nrRemoveCommands(uid string, wanted []string) (removed, notFound []string, err error) {
	existing := nrGetAllowed(uid)
	if len(existing) == 0 {
		return nil, nil, nil
	}
	have := map[string]bool{}
	for _, c := range existing {
		have[c] = true
	}
	target := map[string]bool{}
	for _, c := range wanted {
		target[c] = true
	}
	var remaining []string
	for _, c := range existing {
		if target[c] {
			removed = append(removed, c)
		} else {
			remaining = append(remaining, c)
		}
	}
	for _, c := range wanted {
		if !have[c] {
			notFound = append(notFound, c)
		}
	}
	if len(removed) == 0 {
		return nil, notFound, nil
	}
	if err := nrSetAllowed(uid, remaining); err != nil {
		return nil, nil, err
	}
	return removed, notFound, nil
}

func nrIsCommandAllowed(uid, command string) (restricted, allowed bool) {
	list := nrGetAllowed(uid)
	if len(list) == 0 {
		return false, true
	}
	for _, c := range list {
		if c == strings.ToLower(command) {
			return true, true
		}
	}
	return true, false
}

func formatNRList(cmds []string) string {
	var sb strings.Builder
	for _, c := range cmds {
		sb.WriteString("- " + c + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func init() {
	Register(&Command{
		Pattern:  "zushi",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			wanted := parseNRCommands(ctx.Text)
			if len(wanted) == 0 {
				ctx.Reply(T().ZushiUsage)
				return nil
			}
			uid := ctx.Event.Info.Chat.String()
			added, duplicates, invalid, err := nrAddCommands(uid, wanted)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			if len(added) == 0 {
				if len(duplicates) > 0 {
					ctx.Reply(fmt.Sprintf(T().ZushiDuplicates, strings.Join(duplicates, ", ")))
					return nil
				}
				if len(invalid) > 0 {
					ctx.Reply(fmt.Sprintf(T().ZushiInvalid, strings.Join(invalid, ", ")))
					return nil
				}
				ctx.Reply(T().ZushiUsage)
				return nil
			}
			list := nrGetAllowed(uid)
			ctx.Reply(fmt.Sprintf(T().ZushiAllowed, formatNRList(list)))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "yami",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			uid := ctx.Event.Info.Chat.String()
			list := nrGetAllowed(uid)
			if len(list) == 0 {
				ctx.Reply(T().YamiEmpty)
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().ZushiAllowed, formatNRList(list)))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "ope",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			if strings.TrimSpace(ctx.Text) == "" {
				ctx.Reply(T().OpeUsage)
				return nil
			}
			uid := ctx.Event.Info.Chat.String()
			if strings.ToLower(strings.TrimSpace(ctx.Text)) == "all" {
				if err := nrSetAllowed(uid, nil); err != nil {
					ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
					return nil
				}
				ctx.Reply(T().OpeAllRemoved)
				return nil
			}
			wanted := parseNRCommands(ctx.Text)
			removed, notFound, err := nrRemoveCommands(uid, wanted)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			if len(removed) == 0 {
				if len(notFound) > 0 {
					ctx.Reply(fmt.Sprintf(T().OpeNotFound, strings.Join(notFound, ", ")))
					return nil
				}
				ctx.Reply(T().YamiEmpty)
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().OpeRemoved, formatNRList(removed)))
			return nil
		},
	})
}
