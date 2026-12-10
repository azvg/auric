package plugins

import (
	"fmt"
)

func init() {
	Register(&Command{
		Pattern:  "alive",
		Category: "utility",
		Func: func(ctx *Context) error {
			ctx.Reply(fmt.Sprintf(T().AliveCard,
				formatUptime(),
				CommandCount(),
				string(BotSettings.GetMode()),
				getOS(),
				getRamMB(),
			))
			return nil
		},
	})
}
