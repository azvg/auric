package utility

import (
	"auric/plugins/core"
	"fmt"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "ping",
		Category: "utility",
		Func: func(ctx *core.Context) error {

			resp, err := ctx.ReplySync(core.T().Pong)
			if err != nil {
				return err
			}

			dt := resp.DebugTimings
			botTime := dt.Queue + dt.Marshal +
				dt.GetParticipants + dt.GetDevices +
				dt.GroupEncrypt + dt.PeerEncrypt +
				dt.Send
			ms := float64(botTime.Microseconds()) / 1000

			ctx.QueueEdit(resp.ID, fmt.Sprintf(core.T().PongLatency, ms))
			return nil
		},
	})
}
