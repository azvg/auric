package owner

import (
	"auric/plugins/core"
	"time"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "reboot",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if restartFunc == nil {
				ctx.Reply(core.T().RebootUnavailable)
				return nil
			}
			ctx.Reply(core.T().RebootStarting)
			time.Sleep(time.Second)
			go restartFunc()
			return nil
		},
	})
}
