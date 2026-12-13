package owner

import (
	"auric/plugins/core"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "setprefix",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if ctx.Text == "" {
				ctx.Reply(core.T().SetPrefixUsage)
				return nil
			}
			core.BotSettings.SetPrefixes(ctx.Text)
			if err := core.SaveSettings(); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return err
			}
			display := strings.Join(core.BotSettings.GetPrefixes(), "  ")
			if display == "" {
				display = "(empty)"
			}
			ctx.Reply(fmt.Sprintf(core.T().SetPrefixUpdated, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "setsudo",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			phone, lid := resolveSudoTarget(ctx, ctx.Text)
			if phone == "" && lid == "" {
				ctx.Reply(core.T().SetSudoUsage)
				return nil
			}
			if phone != "" {
				core.BotSettings.AddSudo(phone)
			}
			if lid != "" {
				core.BotSettings.AddSudo(lid)
			}
			if err := core.SaveSettings(); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return err
			}
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(core.T().SudoAdded, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "delsudo",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			phone, lid := resolveSudoTarget(ctx, ctx.Text)
			if phone == "" && lid == "" {
				ctx.Reply(core.T().DelSudoUsage)
				return nil
			}
			removed := false
			if phone != "" && core.BotSettings.RemoveSudo(phone) {
				removed = true
			}
			if lid != "" && core.BotSettings.RemoveSudo(lid) {
				removed = true
			}
			display := phone
			if display == "" {
				display = lid
			}
			if removed {
				_ = core.SaveSettings()
				ctx.Reply(fmt.Sprintf(core.T().SudoRemoved, display))
			} else {
				ctx.Reply(fmt.Sprintf(core.T().SudoNotFound, display))
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "getsudo",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			core.BotSettings.RLock()
			all := make([]string, len(core.BotSettings.Sudoers))
			copy(all, core.BotSettings.Sudoers)
			core.BotSettings.RUnlock()

			var phones []string
			for _, s := range all {
				if core.GetAltID(s+"@lid") == "" {

					phones = append(phones, s)
				}
			}

			if len(phones) == 0 {
				ctx.Reply(core.T().SudoListEmpty)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().SudoList, strings.Join(phones, "\n")))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "setmode",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			switch strings.ToLower(ctx.Text) {
			case "public":
				core.BotSettings.SetMode(core.ModePublic)
				_ = core.SaveSettings()
				ctx.Reply(core.T().ModePublicSet)
			case "private":
				core.BotSettings.SetMode(core.ModePrivate)
				_ = core.SaveSettings()
				ctx.Reply(core.T().ModePrivateSet)
			default:
				ctx.Reply(core.T().SetModeUsage)
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "enablecmd",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			name := strings.ToLower(strings.TrimSpace(ctx.Text))
			if name == "" {
				ctx.Reply(core.T().EnableCmdUsage)
				return nil
			}
			if core.FindCommand(name) == nil {
				ctx.Reply(fmt.Sprintf(core.T().CmdNotFound, name))
				return nil
			}
			core.BotSettings.EnableCmd(name)
			_ = core.SaveSettings()
			ctx.Reply(fmt.Sprintf(core.T().CmdEnabled, name))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "disablecmd",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			name := strings.ToLower(strings.TrimSpace(ctx.Text))
			if name == "" {
				ctx.Reply(core.T().DisableCmdUsage)
				return nil
			}
			if core.FindCommand(name) == nil {
				ctx.Reply(fmt.Sprintf(core.T().CmdNotFound, name))
				return nil
			}
			core.BotSettings.DisableCmd(name)
			_ = core.SaveSettings()
			ctx.Reply(fmt.Sprintf(core.T().CmdDisabledOK, name))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "disablegc",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if core.BotSettings.IsGCDisabled() {
				ctx.Reply(core.T().GCAlreadyDisabled)
				return nil
			}
			core.BotSettings.SetGCDisabled(true)
			_ = core.SaveSettings()
			ctx.Reply(core.T().GCDisabledSet)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "enablegc",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if !core.BotSettings.IsGCDisabled() {
				ctx.Reply(core.T().GCAlreadyEnabled)
				return nil
			}
			core.BotSettings.SetGCDisabled(false)
			_ = core.SaveSettings()
			ctx.Reply(core.T().GCEnabledSet)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "ban",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			phone, lid := resolveSudoTarget(ctx, ctx.Text)
			if phone == "" && lid == "" {
				ctx.Reply(core.T().BanUsage)
				return nil
			}
			if isProtectedBanTarget(phone, lid) {
				ctx.Reply(core.T().BanProtected)
				return nil
			}
			if phone != "" {
				core.BotSettings.BanUser(phone)
			}
			if lid != "" {
				core.BotSettings.BanUser(lid)
			}
			if err := core.SaveSettings(); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return err
			}
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(core.T().UserBanned, display))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "delban",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			phone, lid := resolveSudoTarget(ctx, ctx.Text)
			if phone == "" && lid == "" {
				ctx.Reply(core.T().DelBanUsage)
				return nil
			}
			removed := false
			if phone != "" && core.BotSettings.UnbanUser(phone) {
				removed = true
			}
			if lid != "" && core.BotSettings.UnbanUser(lid) {
				removed = true
			}
			display := phone
			if display == "" {
				display = lid
			}
			if removed {
				_ = core.SaveSettings()
				ctx.Reply(fmt.Sprintf(core.T().UserUnbanned, display))
			} else {
				ctx.Reply(fmt.Sprintf(core.T().UserNotBanned, display))
			}
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "getban",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			core.BotSettings.RLock()
			all := make([]string, len(core.BotSettings.BannedUsers))
			copy(all, core.BotSettings.BannedUsers)
			core.BotSettings.RUnlock()

			var phones []string
			for _, s := range all {
				if core.GetAltID(s+"@lid") == "" {
					phones = append(phones, s)
				}
			}

			if len(phones) == 0 {
				ctx.Reply(core.T().BanListEmpty)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().BanList, strings.Join(phones, "\n")))
			return nil
		},
	})
}

func isProtectedBanTarget(phone, lid string) bool {
	if phone != "" {
		if phone == core.OwnerPhone || core.BotSettings.IsSudo(phone) {
			return true
		}
		if lid == "" {
			lid = core.GetAltID(phone + "@s.whatsapp.net")
		}
	}
	if lid != "" {
		if pn := core.GetAltID(lid + "@lid"); pn != "" && (pn == core.OwnerPhone || core.BotSettings.IsSudo(pn)) {
			return true
		}
	}
	return false
}

func resolveSudoTarget(ctx *core.Context, arg string) (phone, lid string) {
	arg = strings.TrimSpace(arg)

	if arg == "" && !ctx.Event.Info.IsGroup {
		chat := ctx.Event.Info.Chat
		if chat.Server == types.HiddenUserServer {
			phone, lid = core.ResolveJIDString(chat.String())
			if phone == "" && lid == "" {

				lid = chat.User
			}
		}
		return
	}

	return core.ResolveTarget(ctx, arg)
}
