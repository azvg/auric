package utility

import (
	"auric/lang"
	"auric/plugins/core"
	"fmt"
	"strings"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "lang",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if ctx.Text == "" {
				name := core.LangNames[core.BotSettings.GetLanguage()]
				ctx.Reply(fmt.Sprintf(core.T().LangCurrent, name) + "\n\n" + core.LangList())
				return nil
			}

			if !core.BotSettings.IsSudo(ctx.Event.Info.Sender.User) {
				ctx.Reply(core.T().SudoOnly)
				return nil
			}

			code := strings.ToLower(strings.TrimSpace(ctx.Text))
			if _, ok := lang.All[code]; !ok {
				ctx.Reply(fmt.Sprintf(core.T().LangUnknown, code, core.LangList()))
				return nil
			}

			core.BotSettings.SetLanguage(code)
			if err := core.SaveSettings(); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return err
			}

			ctx.Reply(fmt.Sprintf(core.T().LangSet, core.LangNames[code]))
			return nil
		},
	})
}
