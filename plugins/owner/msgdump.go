package owner

import (
	"auric/plugins/core"
	"encoding/json"
	"fmt"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "jsmsg",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			quoted := core.QuotedMsg(ctx)
			var target interface{}
			if quoted != nil {
				target = quoted
			} else {
				target = ctx.Event.Message
			}
			out, err := json.MarshalIndent(target, "", "  ")
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().MsgdumpError, err.Error()))
				return nil
			}
			result := string(out)
			if len(result) > 3500 {
				result = result[:3500] + core.T().MsgdumpTruncated
			}
			ctx.Reply("```" + result + "```")
			return nil
		},
	})
}
