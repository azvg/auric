package owner

import (
	"auric/plugins/core"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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

func editUpdate(ctx *core.Context, chatJID types.JID, msgID, label string, pct int) {
	text := fmt.Sprintf(core.T().UpdateProgress, updateBar(pct), label)
	edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{
		Conversation: proto.String(text),
	})
	ctx.Client.SendMessage(context.Background(), chatJID, edit)

	time.Sleep(250 * time.Millisecond)
}

func gitRun(args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", botSourceDir}, args...)...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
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
		cmd := exec.Command("go", "build",
			"-ldflags", ldflags,
			"-trimpath",
			"-o", tmpPath,
			".",
		)
		cmd.Dir = botSourceDir
		buildDone <- cmd.Run()
	}()

	ticker := time.NewTicker(2 * time.Second)
	pct := 52
	var buildErr error
buildLoop:
	for {
		select {
		case buildErr = <-buildDone:
			ticker.Stop()
			break buildLoop
		case <-ticker.C:
			if pct < 88 {
				pct += 3
				editUpdate(ctx, chatJID, msgID, core.T().UpdateBuilding, pct)
			}
		}
	}

	if buildErr != nil {
		_ = os.Remove(tmpPath)
		editUpdate(ctx, chatJID, msgID, fmt.Sprintf(core.T().UpdateBuildFailed, buildErr.Error()), pct)
		return
	}
	editUpdate(ctx, chatJID, msgID, core.T().UpdateBuildDone, 90)

	if err := os.Rename(tmpPath, exePath); err != nil {
		msg := fmt.Sprintf(core.T().UpdateBinaryFail, tmpPath, exePath)
		editUpdate(ctx, chatJID, msgID, msg, 90)
		return
	}
	editUpdate(ctx, chatJID, msgID, core.T().UpdateBinaryReplaced, 95)

	text := core.T().UpdateDone + "\n" + updateBar(100)
	edit := ctx.Client.BuildEdit(chatJID, msgID, &waProto.Message{Conversation: proto.String(text)})
	ctx.Client.SendMessage(context.Background(), chatJID, edit)
	time.Sleep(600 * time.Millisecond)

	if restartFunc != nil {
		go restartFunc()
	}
}

func init() {
	core.Register(&core.Command{
		Pattern:  "update",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if botSourceDir == "" {
				if os.Getenv("DYNO") != "" {
					herokuUpdate(ctx)
					return nil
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

func herokuUpdate(ctx *core.Context) {
	key := os.Getenv("HEROKU_API_KEY")
	app := os.Getenv("HEROKU_APP_NAME")
	if key == "" || app == "" {
		ctx.Reply(core.T().UpdateHerokuSetup)
		return
	}
	repo := os.Getenv("UPDATE_REPO")
	if repo == "" {
		repo = "azvg/auric"
	}
	body := fmt.Sprintf(`{"source_blob":{"url":"https://github.com/%s/archive/refs/heads/main.tar.gz"}}`, repo)
	req, err := http.NewRequest("POST", "https://api.heroku.com/apps/"+app+"/builds", bytes.NewBufferString(body))
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().UpdateCheckFail, err.Error()))
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/vnd.heroku+json; version=3")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().UpdateCheckFail, err.Error()))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		ctx.Reply(fmt.Sprintf(core.T().UpdateCheckFail, resp.Status))
		return
	}
	ctx.Reply(core.T().UpdateHerokuStarted)
}
