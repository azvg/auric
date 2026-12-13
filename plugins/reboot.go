package plugins

import (
	"time"
)

func init() {
	Register(&Command{
		Pattern:  "reboot",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			if restartFunc == nil {
				ctx.Reply(T().RebootUnavailable)
				return nil
			}
			ctx.Reply(T().RebootStarting)
			time.Sleep(time.Second)
			go restartFunc()
			return nil
		},
	})
}
