package utility

import (
	"auric/plugins/core"
	"fmt"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "alive",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			ctx.Reply(fmt.Sprintf(core.T().AliveCard,
				core.FormatUptime(),
				core.CommandCount(),
				string(core.BotSettings.GetMode()),
				core.GetOS(),
				core.GetRamMB(),
			))
			return nil
		},
	})
}
