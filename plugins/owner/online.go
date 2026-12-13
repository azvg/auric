package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

var (
	presenceLoop   context.CancelFunc
	presenceLoopMu sync.Mutex
)

func StartOnlineLoop(client *whatsmeow.Client) {
	if client == nil {
		return
	}
	presenceLoopMu.Lock()
	defer presenceLoopMu.Unlock()
	if presenceLoop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	presenceLoop = cancel
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		_ = client.SendPresence(context.Background(), types.PresenceAvailable)
		for {
			select {
			case <-ticker.C:
				_ = client.SendPresence(context.Background(), types.PresenceAvailable)
			case <-ctx.Done():
				_ = client.SendPresence(context.Background(), types.PresenceUnavailable)
				return
			}
		}
	}()
}

func StopOnlineLoop() {
	presenceLoopMu.Lock()
	defer presenceLoopMu.Unlock()
	if presenceLoop != nil {
		presenceLoop()
		presenceLoop = nil
	}
}

func init() {
	core.Register(&core.Command{
		Pattern:  "online",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			switch arg {
			case "on":
				if core.BotSettings.IsOnlineMode() {
					ctx.Reply(core.T().OnlineAlready)
					return nil
				}
				core.BotSettings.SetOnlineMode(true)
				_ = core.SaveSettings()
				StartOnlineLoop(ctx.Client)
				ctx.Reply(core.T().OnlineOn)
			case "off":
				if !core.BotSettings.IsOnlineMode() {
					ctx.Reply(core.T().OfflineAlready)
					return nil
				}
				core.BotSettings.SetOnlineMode(false)
				_ = core.SaveSettings()
				StopOnlineLoop()
				ctx.Reply(core.T().OnlineOff)
			default:
				status := "off"
				if core.BotSettings.IsOnlineMode() {
					status = "on"
				}
				ctx.Reply(fmt.Sprintf(core.T().OnlineStatus, status))
			}
			return nil
		},
	})
}
