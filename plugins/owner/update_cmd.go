package owner

import (
	"auric/plugins/core"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var botSourceDir string
var restartFunc func()

func InitSourceDir(dir string) { botSourceDir = dir }

func SetRestartFunc(f func()) { restartFunc = f }

const updateBarWidth = 22

func updateBar(pct int) string {
	filled := updateBarWidth * pct / 100
	var sb strings.Builder
	if filled > 0 {
		sb.WriteString("*")
		for range filled {
			sb.WriteRune('━')
		}
		sb.WriteString("*")
	}
	for i := filled; i < updateBarWidth; i++ {
		sb.WriteRune('─')
	}
	fmt.Fprintf(&sb, "  %d%%", pct)
	return sb.String()
}

func FinishPendingUpdate(client *whatsmeow.Client) {
	pending := core.GetBotSetting("update_msg")
	if pending == "" {
		return
	}
	core.SetBotSetting("update_msg", "")
	chat, msgID, ok := strings.Cut(pending, "|")
	if !ok {
		return
	}
	chatJID, err := types.ParseJID(chat)
	if err != nil {
		return
	}
	text := core.T().UpdateDone + "\n" + updateBar(100)
	edit := client.BuildEdit(chatJID, types.MessageID(msgID), &waProto.Message{Conversation: proto.String(text)})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client.SendMessage(ctx, chatJID, edit)
}

func editUpdate(ctx *core.Context, chatJID types.JID, msgID, label string, pct int) {
	text := fmt.Sprintf(core.T().UpdateProgress, updateBar(pct), label)
	edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{
		Conversation: proto.String(text),
	})
	ctx.Client.SendMessage(context.Background(), chatJID, edit)

	time.Sleep(250 * time.Millisecond)
}

func gitRun(args ...string) error {
	_ = exec.Command("git", "config", "--global", "--add", "safe.directory", botSourceDir).Run()
	cmd := exec.Command("git", append([]string{"-C", botSourceDir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return nil
}

func pendingCommits() (int, error) {
	if err := gitRun("fetch", "origin", "--quiet"); err != nil {
		return 0, err
	}
	out, err := exec.Command("git", "-C", botSourceDir, "rev-list", "HEAD..FETCH_HEAD", "--count").Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func buildAndRestart(ctx *core.Context, chatJID types.JID, msgID types.MessageID) {
	editUpdate(ctx, chatJID, msgID, core.T().UpdateBuilding, 50)

	exePath, err := os.Executable()
	if err != nil {
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateExeFailed, err.Error()), 50)
		return
	}
	exePath, _ = filepath.EvalSymlinks(exePath)
	tmpPath := exePath + ".new"
	ldflags := fmt.Sprintf("-s -w -X main.sourceDir=%s", botSourceDir)

	buildDone := make(chan error, 1)
	go func() {
		goBin, err := goBinary()
		if err != nil {
			buildDone <- err
			return
		}
		cmd := exec.Command(goBin, "build",
			"-ldflags", ldflags,
			"-trimpath",
			"-o", tmpPath,
			".",
		)
		cmd.Dir = botSourceDir
		out, err := cmd.CombinedOutput()
		if err != nil && len(out) > 0 {
			err = fmt.Errorf("%s", strings.TrimSpace(string(out)))
		}
		buildDone <- err
	}()

	ticker := time.NewTicker(time.Second)
	pct := 52
	var buildErr error
buildLoop:
	for {
		select {
		case buildErr = <-buildDone:
			ticker.Stop()
			break buildLoop
		case <-ticker.C:
			if pct < 97 {
				pct += 2
				editUpdate(ctx, chatJID, msgID, core.T().UpdateBuilding, pct)
			}
		}
	}

	if buildErr != nil {
		_ = os.Remove(tmpPath)
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateBuildFailed, buildErr.Error()), pct)
		return
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		msg := fmt.Sprintf(core.T().UpdateBinaryFail, tmpPath, exePath)
		editUpdate(ctx, chatJID, msgID, msg, pct)
		return
	}

	text := core.T().UpdateDone + "\n" + updateBar(100)
	edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{Conversation: proto.String(text)})
	ctx.Client.SendMessage(context.Background(), chatJID, edit)
	time.Sleep(2 * time.Second)

	if restartFunc != nil {
		go restartFunc()
	}
}

func goBinary() (string, error) {
	if path, err := exec.LookPath("go"); err == nil {
		return path, nil
	}
	toolchain := filepath.Join(botSourceDir, ".go-toolchain")
	goBin := filepath.Join(toolchain, "go", "bin", "go")
	if _, err := os.Stat(goBin); err == nil {
		return goBin, nil
	}
	if err := os.MkdirAll(toolchain, 0o755); err != nil {
		return "", err
	}
	url := fmt.Sprintf("https://go.dev/dl/go1.26.0.%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	archive := filepath.Join(toolchain, "go.tar.gz")
	if err := exec.Command("curl", "-fsSL", "-o", archive, url).Run(); err != nil {
		if err := exec.Command("wget", "-q", "-O", archive, url).Run(); err != nil {
			return "", err
		}
	}
	if err := exec.Command("tar", "-xzf", archive, "-C", toolchain).Run(); err != nil {
		return "", err
	}
	_ = os.Remove(archive)
	return goBin, nil
}

func init() {
	core.Register(&core.Command{
		Pattern:  "update",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if botSourceDir == "" {
				if os.Getenv("DYNO") != "" {
					return herokuUpdate(ctx)
				}
				ctx.Reply(core.T().UpdateNoSource)
				return nil
			}

			mode := strings.ToLower(strings.TrimSpace(ctx.Text))

			if mode == "" {
				resp, err := ctx.ReplySync(core.T().UpdateChecking)
				if err != nil {
					return err
				}
				n, err := pendingCommits()
				if err != nil {
					edit := ctx.Client.BuildEdit(ctx.Event.Info.Chat, resp.ID, &waProto.Message{
						Conversation: proto.String(fmt.Sprintf(core.T().UpdateCheckFail, err.Error())),
					})
					ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, edit)
					return nil
				}
				var msg string
				if n == 0 {
					msg = core.T().UpdateUpToDate
				} else {
					msg = fmt.Sprintf(core.T().UpdateAvailable, n)
				}
				edit := ctx.Client.BuildEdit(ctx.Event.Info.Chat, resp.ID, &waProto.Message{
					Conversation: proto.String(msg),
				})
				ctx.Client.SendMessage(context.Background(), ctx.Event.Info.Chat, edit)
				return nil
			}

			if mode != "now" && mode != "rebuild" {
				ctx.Reply(core.T().UpdateUsage)
				return nil
			}

			chatJID := ctx.Event.Info.Chat
			resp, err := ctx.ReplySync(core.T().UpdateStarting + "\n" + updateBar(0) + "\n> " + core.T().UpdateStartingLabel)
			if err != nil {
				return err
			}
			msgID := resp.ID

			if mode == "rebuild" {
				buildAndRestart(ctx, chatJID, msgID)
				return nil
			}

			editUpdate(ctx, chatJID, msgID, core.T().UpdateFetching, 5)
			if err := gitRun("fetch", "origin", "--quiet"); err != nil {
				editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateFetchFailed, err.Error()), 5)
				return nil
			}
			editUpdate(ctx, chatJID, msgID, core.T().UpdateFetchDone, 15)

			out, _ := exec.Command("git", "-C", botSourceDir, "rev-list", "HEAD..FETCH_HEAD", "--count").Output()
			if strings.TrimSpace(string(out)) == "0" {
				text := core.T().UpdateAlready + "\n" + updateBar(100)
				edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{Conversation: proto.String(text)})
				ctx.Client.SendMessage(context.Background(), chatJID, edit)
				return nil
			}

			editUpdate(ctx, chatJID, msgID, core.T().UpdatePulling, 20)
			if err := gitRun("pull", "--ff-only"); err != nil {
				editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdatePullFailed, err.Error()), 20)
				return nil
			}
			editUpdate(ctx, chatJID, msgID, core.T().UpdatePullDone, 45)

			buildAndRestart(ctx, chatJID, msgID)
			return nil
		},
	})
}

func updateRepo() string {
	repo := os.Getenv("UPDATE_REPO")
	if repo == "" {
		repo = "azvg/auric"
	}
	return repo
}

func githubJSON(url string, out any) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Auric")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func latestCommit(repo string) (string, error) {
	var data struct {
		SHA string `json:"sha"`
	}
	err := githubJSON("https://api.github.com/repos/"+repo+"/commits/main", &data)
	return data.SHA, err
}

func pendingHerokuCommits(repo, stored, latest string) (int, error) {
	if stored == "" {
		return 1, nil
	}
	if stored == latest {
		return 0, nil
	}
	var data struct {
		AheadBy int `json:"ahead_by"`
	}
	err := githubJSON("https://api.github.com/repos/"+repo+"/compare/"+stored+"...main", &data)
	if err != nil {
		return 0, err
	}
	if data.AheadBy == 0 {
		return 1, nil
	}
	return data.AheadBy, nil
}

func herokuRequest(method, path, key, body string, out any) error {
	var reader *bytes.Buffer
	if body != "" {
		reader = bytes.NewBufferString(body)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req, err := http.NewRequest(method, "https://api.heroku.com"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/vnd.heroku+json; version=3")
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func herokuUpdate(ctx *core.Context) error {
	mode := strings.ToLower(strings.TrimSpace(ctx.Text))
	repo := updateRepo()
	chatJID := ctx.Event.Info.Chat

	if mode == "" {
		resp, err := ctx.ReplySync(core.T().UpdateChecking)
		if err != nil {
			return err
		}
		latest, err := latestCommit(repo)
		var n int
		if err == nil {
			n, err = pendingHerokuCommits(repo, core.GetBotSetting("update_commit"), latest)
		}
		var msg string
		if err != nil {
			msg = fmt.Sprintf(core.T().UpdateCheckFail, err.Error())
		} else if n == 0 {
			msg = core.T().UpdateUpToDate
		} else {
			msg = fmt.Sprintf(core.T().UpdateAvailable, n)
		}
		edit := ctx.Client.BuildEdit(chatJID, resp.ID, &waProto.Message{
			Conversation: proto.String(msg),
		})
		ctx.Client.SendMessage(context.Background(), chatJID, edit)
		return nil
	}

	if mode != "now" && mode != "rebuild" {
		ctx.Reply(core.T().UpdateUsage)
		return nil
	}

	key := os.Getenv("HEROKU_API_KEY")
	app := os.Getenv("HEROKU_APP_NAME")
	if key == "" || app == "" {
		ctx.Reply(core.T().UpdateHerokuSetup)
		return nil
	}

	resp, err := ctx.ReplySync(core.T().UpdateStarting + "\n" + updateBar(0) + "\n> " + core.T().UpdateStartingLabel)
	if err != nil {
		return err
	}
	msgID := resp.ID

	editUpdate(ctx, chatJID, msgID, core.T().UpdateFetching, 5)
	latest, err := latestCommit(repo)
	if err != nil {
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateFetchFailed, err.Error()), 5)
		return nil
	}
	editUpdate(ctx, chatJID, msgID, core.T().UpdateFetchDone, 15)

	stored := core.GetBotSetting("update_commit")
	if mode == "now" && stored != "" && stored == latest {
		text := core.T().UpdateAlready + "\n" + updateBar(100)
		edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{Conversation: proto.String(text)})
		ctx.Client.SendMessage(context.Background(), chatJID, edit)
		return nil
	}

	editUpdate(ctx, chatJID, msgID, core.T().UpdatePulling, 20)
	body := fmt.Sprintf(`{"source_blob":{"url":"https://github.com/%s/archive/refs/heads/main.tar.gz"}}`, repo)
	var build struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := herokuRequest("POST", "/apps/"+app+"/builds", key, body, &build); err != nil {
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdatePullFailed, err.Error()), 20)
		return nil
	}
	core.SetBotSetting("update_commit", latest)
	core.SetBotSetting("update_msg", chatJID.String()+"|"+string(msgID))
	editUpdate(ctx, chatJID, msgID, core.T().UpdatePullDone, 45)
	editUpdate(ctx, chatJID, msgID, core.T().UpdateBuilding, 50)

	pct := 52
	deadline := time.Now().Add(15 * time.Minute)
	for build.Status == "pending" && time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		if pct < 100 {
			pct += 6
			if pct > 100 {
				pct = 100
			}
			editUpdate(ctx, chatJID, msgID, core.T().UpdateBuilding, pct)
		}
		var status struct {
			Status string `json:"status"`
		}
		if err := herokuRequest("GET", "/apps/"+app+"/builds/"+build.ID, key, "", &status); err == nil {
			build.Status = status.Status
		}
	}

	if build.Status != "succeeded" {
		core.SetBotSetting("update_commit", stored)
		core.SetBotSetting("update_msg", "")
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateBuildFailed, build.Status), pct)
		return nil
	}
	text := core.T().UpdateDone + "\n" + updateBar(100)
	edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{Conversation: proto.String(text)})
	ctx.Client.SendMessage(context.Background(), chatJID, edit)
	return nil
}
