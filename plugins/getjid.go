package plugins

func init() {
	Register(&Command{
		Pattern:  "jid",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			quoted := QuotedMsg(ctx)
			if quoted != nil {

				phone := ctx.Event.Info.SenderAlt.User
				if phone == "" {

					phone = GetAltID(ctx.Event.Info.Sender.String())
				}
				if phone == "" {
					phone = ctx.Event.Info.Sender.User
				}
				ctx.Reply(phone + "@s.whatsapp.net")
			} else {
				ctx.Reply(ctx.Event.Info.Chat.String())
			}
			return nil
		},
	})
}
