package owner

import (
	"auric/plugins/core"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var pluginHTTPClient = &http.Client{Timeout: 30 * time.Second}

const pluginMaxBytes = 1 << 20

func validPluginName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func init() {
	core.Register(&core.Command{
		Pattern:  "plugin",
		IsOwner:  true,
		Category: "owner",
		Func:     pluginCmd,
	})
	core.Register(&core.Command{
		Pattern:  "remove",
		IsOwner:  true,
		Category: "owner",
		Func:     pluginCmd,
	})
	core.Register(&core.Command{
		Pattern:  "plugins",
		IsSudo:   true,
		Category: "owner",
		Func:     listPluginsCmd,
	})
}

type gistFile struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

type gistResponse struct {
	Files map[string]gistFile `json:"files"`
}

func fetchGist(gistID string) (filename, content string, err error) {
	url := "https://api.github.com/gists/" + gistID
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "auric-bot")
	resp, err := pluginHTTPClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("gist fetch failed: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, pluginMaxBytes))
	if err != nil {
		return "", "", err
	}
	var gist gistResponse
	if err = json.Unmarshal(body, &gist); err != nil {
		return "", "", fmt.Errorf("invalid gist response: %w", err)
	}
	names := make([]string, 0, len(gist.Files))
	for name := range gist.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		file := gist.Files[name]
		if strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".txt") {
			content := strings.TrimSpace(file.Content)
			if strings.HasPrefix(content, "package plugins") || strings.HasPrefix(content, "package ext") {
				return file.Filename, file.Content, nil
			}
		}
	}
	return "", "", fmt.Errorf("no valid plugin file found in gist")
}

func extractGistID(input string) string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(input), "/"), "/")
	for _, part := range parts {
		if len(part) >= 20 && isHex(part) {
			return part
		}
	}
	return parts[len(parts)-1]
}

func isHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func fetchGistRaw(arg string) (string, string, error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(arg), "/"), "/")
	user := ""
	for i, part := range parts {
		if strings.Contains(part, "gist.github.com") && i+1 < len(parts) {
			user = parts[i+1]
		}
	}
	if user == "" {
		return "", "", fmt.Errorf("gist user not found")
	}
	url := "https://gist.githubusercontent.com/" + user + "/" + extractGistID(arg) + "/raw"
	resp, err := pluginHTTPClient.Get(url)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("gist fetch failed: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, pluginMaxBytes))
	if err != nil {
		return "", "", err
	}
	name := "plugin.go"
	if resp.Request != nil && resp.Request.URL != nil {
		if base := filepath.Base(resp.Request.URL.Path); strings.HasSuffix(base, ".go") {
			name = base
		}
	}
	return name, string(body), nil
}

func pluginCmd(ctx *core.Context) error {
	arg := strings.TrimSpace(ctx.Text)

	if ctx.Matched == "remove" {
		if arg == "" {
			ctx.Reply(core.T().PluginRemoveUsage)
			return nil
		}
		name := strings.TrimPrefix(arg, "ext_")
		name = strings.TrimSuffix(name, ".go")
		if !validPluginName(name) {
			ctx.Reply(fmt.Sprintf(core.T().PluginRemoveFail, "invalid plugin name"))
			return nil
		}
		pluginPath := filepath.Join("plugins", "ext", "ext_"+name+".go")
		if _, err := os.Stat(pluginPath); os.IsNotExist(err) {
			ctx.Reply(fmt.Sprintf(core.T().PluginNotFound, arg))
			return nil
		}
		if err := os.Remove(pluginPath); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().PluginRemoveFail, err.Error()))
			return nil
		}
		ctx.Reply(fmt.Sprintf(core.T().PluginRemoved, arg))
		rebuildAndRestart(ctx)
		return nil
	}

	if arg == "" {
		ctx.Reply(core.T().PluginManager)
		return nil
	}

	ctx.Reply(core.T().PluginFetching)

	var filename, content string
	var err error

	if strings.Contains(arg, "gist.github.com") || strings.Contains(arg, "gist.com") {
		filename, content, err = fetchGistRaw(arg)
		if err != nil {
			filename, content, err = fetchGist(extractGistID(arg))
		}
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().PluginFetchFail, err.Error()))
			return nil
		}
	} else {
		rawURL := arg
		if !strings.HasPrefix(rawURL, "http") {
			rawURL = "https://" + rawURL
		}
		if strings.Contains(rawURL, "github.com") && strings.Contains(rawURL, "/blob/") {
			rawURL = strings.Replace(rawURL, "github.com", "raw.githubusercontent.com", 1)
			rawURL = strings.Replace(rawURL, "/blob/", "/", 1)
		}
		resp, err2 := pluginHTTPClient.Get(rawURL)
		if err2 != nil {
			ctx.Reply(fmt.Sprintf(core.T().PluginURLFail, err2.Error()))
			return nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			ctx.Reply(fmt.Sprintf(core.T().PluginURLFail, resp.Status))
			return nil
		}
		body, err2 := io.ReadAll(io.LimitReader(resp.Body, pluginMaxBytes))
		if err2 != nil {
			ctx.Reply(fmt.Sprintf(core.T().PluginURLFail, err2.Error()))
			return nil
		}
		content = string(body)
		parts := strings.Split(rawURL, "/")
		filename = parts[len(parts)-1]
		if !strings.HasSuffix(filename, ".go") {
			filename += ".go"
		}
	}

	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "package plugins") {
		content = strings.Replace(content, "package plugins", "package ext", 1)
	} else if !strings.HasPrefix(trimmed, "package ext") {
		ctx.Reply(core.T().PluginRejected)
		return nil
	}

	pluginName := "ext_" + strings.TrimPrefix(strings.TrimSuffix(filepath.Base(filename), ".go"), "ext_")
	pluginName = strings.TrimSuffix(pluginName, ".txt") + ".go"
	if !validPluginName(strings.TrimSuffix(strings.TrimPrefix(pluginName, "ext_"), ".go")) {
		ctx.Reply(core.T().PluginRejected)
		return nil
	}
	pluginPath := filepath.Join("plugins", "ext", pluginName)

	if err = os.WriteFile(pluginPath, []byte(content), 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().PluginSaveFail, err.Error()))
		return nil
	}

	ctx.Reply(fmt.Sprintf(core.T().PluginSaved, pluginName))
	rebuildAndRestart(ctx)
	return nil
}

func rebuildAndRestart(ctx *core.Context) {
	exePath, _ := os.Executable()
	tmpPath := exePath + ".new"
	cmd := exec.Command("go", "build", "-o", tmpPath, ".")
	cmd.Dir, _ = os.Getwd()
	out, buildErr := cmd.CombinedOutput()
	if buildErr != nil {
		ctx.Reply(fmt.Sprintf(core.T().PluginBuildFail, buildErr.Error()+" "+string(out)))
		return
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().PluginBinaryFail, err.Error()))
		return
	}
	ctx.Reply(core.T().PluginDone)
	if restartFunc != nil {
		go restartFunc()
	}
}

func listPluginsCmd(ctx *core.Context) error {
	entries, err := os.ReadDir("plugins")
	if err != nil {
		ctx.Reply(core.T().PluginDirFail)
		return nil
	}
	var found []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "ext_") && strings.HasSuffix(e.Name(), ".go") {
			name := strings.TrimPrefix(e.Name(), "ext_")
			name = strings.TrimSuffix(name, ".go")
			found = append(found, "  - "+name)
		}
	}
	if len(found) == 0 {
		ctx.Reply(core.T().PluginNone)
		return nil
	}
	ctx.Reply(fmt.Sprintf(core.T().PluginList, strings.Join(found, "\n")))
	return nil
}
