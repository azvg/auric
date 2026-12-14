package owner

import (
	"auric/plugins/core"
	"context"
	"os/exec"
	"strings"
	"time"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "run",
		IsOwner:  true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if strings.TrimSpace(ctx.Text) == "" {
				ctx.Reply(core.T().RunUsage)
				return nil
			}
			cmdCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			out, err := exec.CommandContext(cmdCtx, "sh", "-c", ctx.Text).CombinedOutput()
			result := strings.TrimSpace(string(out))
			if result == "" && err != nil {
				result = err.Error()
			}
			if result == "" {
				result = core.T().RunDone
			}
			if len(result) > 3500 {
				result = result[:3500]
			}
			ctx.Reply("```" + result + "```")
			return nil
		},
	})
}
