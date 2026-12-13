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
				FormatUptime(),
				CommandCount(),
				string(BotSettings.GetMode()),
				GetOS(),
				GetRamMB(),
			))
			return nil
		},
	})
}
