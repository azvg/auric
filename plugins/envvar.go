package plugins

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
)

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func validEnvValue(value string) bool {
	return !strings.ContainsAny(value, "\r\n")
}

func maskEnvValue(key, value string) string {
	upper := strings.ToUpper(key)
	for _, marker := range []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "COOKIE", "DATABASE_URL", "DSN", "AUTH", "PRIVATE", "API_KEY"} {
		if strings.Contains(upper, marker) {
			return "********"
		}
	}
	return value
}

func init() {
	Register(&Command{
		Pattern:  "setvar",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			arg := strings.TrimSpace(ctx.Text)
			if arg == "" {
				ctx.Reply(T().SetVarUsage)
				return nil
			}
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) != 2 {
				ctx.Reply(T().SetVarInvalid)
				return nil
			}
			key := strings.ToUpper(strings.TrimSpace(parts[0]))
			value := strings.TrimSpace(parts[1])
			if !validEnvKey(key) {
				ctx.Reply("Invalid variable name.")
				return nil
			}
			if !validEnvValue(value) {
				ctx.Reply("Value must not contain newlines.")
				return nil
			}
			if err := updateEnvFile(key, value); err != nil {
				ctx.Reply("Failed to update: " + err.Error())
				return nil
			}
			os.Setenv(key, value)
			applySettingFromEnv(key, value, ctx.Client)
			ctx.Reply(fmt.Sprintf(T().SetVarOK, key, value))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "allvar",
		IsOwner:  true,
		Category: "owner",
		Func: func(ctx *Context) error {
			data, err := os.ReadFile(".env")
			if err != nil {
				ctx.Reply(T().GetVarFailed)
				return nil
			}
			vars := map[string]string{}
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if idx := strings.Index(line, "="); idx != -1 {
					vars[line[:idx]] = line[idx+1:]
				}
			}
			if len(vars) == 0 {
				ctx.Reply(T().AllVarEmpty)
				return nil
			}
			keys := make([]string, 0, len(vars))
			for k := range vars {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var sb strings.Builder
			sb.WriteString("*Environment Variables:*\n\n")
			for _, k := range keys {
				sb.WriteString("`" + k + "=" + maskEnvValue(k, vars[k]) + "`\n")
			}
			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "getvar",
		IsOwner:  true,
		Category: "owner",
		Func: func(ctx *Context) error {
			data, err := os.ReadFile(".env")
			if err != nil {
				ctx.Reply(T().GetVarFailed)
				return nil
			}
			var sb strings.Builder
			sb.WriteString("*Environment Variables:*\n\n")
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if idx := strings.Index(line, "="); idx != -1 {
					key, val := line[:idx], line[idx+1:]
					sb.WriteString("`" + key + "=" + maskEnvValue(key, val) + "`\n")
				} else {
					sb.WriteString("`" + line + "`\n")
				}
			}
			ctx.Reply(strings.TrimRight(sb.String(), "\n"))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "delvar",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			key := strings.ToUpper(strings.TrimSpace(ctx.Text))
			if key == "" {
				ctx.Reply(T().DelVarUsage)
				return nil
			}
			if !validEnvKey(key) {
				ctx.Reply("Invalid variable name.")
				return nil
			}
			if err := updateEnvFile(key, ""); err != nil {
				ctx.Reply("Failed: " + err.Error())
				return nil
			}
			os.Unsetenv(key)
			ctx.Reply(fmt.Sprintf(T().DelVarOK, key))
			return nil
		},
	})
}

func updateEnvFile(key, value string) error {
	data, err := os.ReadFile(".env")
	if err != nil {
		data = []byte{}
	}
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) < 1 {
			continue
		}
		if strings.TrimSpace(parts[0]) == key {
			if value == "" {
				lines = append(lines[:i], lines[i+1:]...)
			} else {
				lines[i] = key + "=" + value
			}
			found = true
			break
		}
	}
	if !found && value != "" {
		lines = append(lines, key+"="+value)
	}
	result := strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
	tmp, err := os.CreateTemp(".", ".env.tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write([]byte(result)); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0600); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), ".env")
}

func applySettingFromEnv(key, value string, client *whatsmeow.Client) {
	if key == "TZ" {
		if loc, err := time.LoadLocation(value); err == nil {
			time.Local = loc
		}
		return
	}
	on := value == "true"
	switch key {
	case "ALWAYS_ONLINE":
		BotSettings.SetOnlineMode(on)
		if on {
			StartOnlineLoop(client)
		} else {
			StopOnlineLoop()
		}
		SaveSettings()
	case "AUTO_STATUS_VIEW":
		BotSettings.SetAutoStatusView(on)
		SetAutoViewStatus(on)
		SaveSettings()
	case "CALL_REJECT":
		BotSettings.SetCallReject(on)
		SetCallReject(on)
		SaveSettings()
	case "ANTI_DELETE":
		BotSettings.SetAntiDelete(on)
		SetAntiDeleteEnabled(on)
		SaveSettings()
	case "READ_MSGS":
		BotSettings.SetAutoRead(on)
		SetAutoReadEnabled(on)
		SaveSettings()
	case "BOT_MODE":
		BotSettings.SetMode(Mode(value))
		SaveSettings()
	case "BOT_LANG":
		BotSettings.SetLanguage(value)
	case "BOT_PREFIX":
		BotSettings.SetPrefixes(value)
		SaveSettings()
	}
}
