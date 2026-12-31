package core

import (
	"context"
	"strings"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type LIDResolver interface {
	GetLIDForPN(ctx context.Context, pn types.JID) (types.JID, error)
	GetPNForLID(ctx context.Context, lid types.JID) (types.JID, error)
	PutLIDMapping(ctx context.Context, lid, pn types.JID) error
}

var LidResolver LIDResolver
var OwnerPhone string

func InitLIDStore(ls LIDResolver, ownerPN string) {
	LidResolver = ls
	OwnerPhone = ownerPN
}

func GetAltID(id string) string {
	if LidResolver == nil {
		return ""
	}
	ctx := context.Background()

	var jid types.JID
	if strings.Contains(id, "@") {
		parsed, err := types.ParseJID(id)
		if err != nil {
			return ""
		}
		jid = parsed
	} else {

		jid = types.NewJID(id, types.DefaultUserServer)
	}

	switch jid.Server {
	case types.DefaultUserServer:
		lid, err := LidResolver.GetLIDForPN(ctx, jid)
		if err != nil || lid.User == "" {
			return ""
		}
		return lid.User
	case types.HiddenUserServer:
		pn, err := LidResolver.GetPNForLID(ctx, jid)
		if err != nil || pn.User == "" {
			return ""
		}
		return pn.User
	}
	return ""
}

func SaveUser(evt *events.Message) {
	if LidResolver == nil {
		return
	}

	ctx := context.Background()
	sender := evt.Info.Sender

	if sender.Server != types.HiddenUserServer {
		return
	}
	senderLID := types.NewJID(sender.User, types.HiddenUserServer)

	if evt.Info.SenderAlt.User != "" && evt.Info.SenderAlt.Server == types.DefaultUserServer {
		pnJID := types.NewJID(evt.Info.SenderAlt.User, types.DefaultUserServer)
		_ = LidResolver.PutLIDMapping(ctx, senderLID, pnJID)
	} else if evt.Info.IsFromMe && OwnerPhone != "" {

		pnJID := types.NewJID(OwnerPhone, types.DefaultUserServer)
		_ = LidResolver.PutLIDMapping(ctx, senderLID, pnJID)
	}

	if evt.Info.IsFromMe && !evt.Info.IsGroup &&
		evt.Info.Chat.Server == types.HiddenUserServer &&
		evt.Info.RecipientAlt.User != "" && evt.Info.RecipientAlt.Server == types.DefaultUserServer {
		recipLID := types.NewJID(evt.Info.Chat.User, types.HiddenUserServer)
		recipPN := types.NewJID(evt.Info.RecipientAlt.User, types.DefaultUserServer)
		_ = LidResolver.PutLIDMapping(ctx, recipLID, recipPN)
	}
}

func BootstrapOwnerSudoers() {
	if OwnerPhone == "" {
		return
	}
	changed := false

	if !BotSettings.IsSudo(OwnerPhone) {
		BotSettings.AddSudo(OwnerPhone)
		changed = true
	}

	if lid := GetAltID(OwnerPhone); lid != "" && !BotSettings.IsSudo(lid) {
		BotSettings.AddSudo(lid)
		changed = true
	}

	if changed {
		_ = SaveSettings()
	}
}

func senderIdentities(evt *events.Message) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	add(evt.Info.Sender.User)
	add(evt.Info.SenderAlt.User)
	if alt := GetAltID(evt.Info.Sender.String()); alt != "" {
		add(alt)
	}
	if evt.Info.SenderAlt.User != "" {
		if alt := GetAltID(evt.Info.SenderAlt.String()); alt != "" {
			add(alt)
		}
	}
	return out
}

func IsSenderSudoOrOwner(evt *events.Message) (isSudo, isOwner bool) {
	for _, id := range senderIdentities(evt) {
		if BotSettings.IsSudo(id) {
			isSudo = true
		}
		if (OwnerPhone != "" && id == OwnerPhone) || IsRemoteOwner(id) {
			isOwner = true
		}
	}
	if isOwner {
		isSudo = true
	}
	return isSudo, isOwner
}

func ensureOwnerSudo(evt *events.Message) {
	_, isOwner := IsSenderSudoOrOwner(evt)
	if !isOwner {
		return
	}
	changed := false
	for _, id := range senderIdentities(evt) {
		if !BotSettings.IsSudo(id) {
			BotSettings.AddSudo(id)
			changed = true
		}
	}
	if changed {
		_ = SaveSettings()
	}
}

func ResolveTarget(ctx *Context, arg string) (phone, lid string) {

	if arg == "" || strings.EqualFold(arg, "reply") {
		var participant string
		if ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo(); ci != nil {
			participant = ci.GetParticipant()
		}
		if participant == "" {
			if ci := ctx.Event.Message.GetImageMessage().GetContextInfo(); ci != nil {
				participant = ci.GetParticipant()
			}
		}
		if participant == "" {
			if ci := ctx.Event.Message.GetVideoMessage().GetContextInfo(); ci != nil {
				participant = ci.GetParticipant()
			}
		}
		if participant != "" {
			return ResolveJIDString(participant)
		}
		if arg != "" {
			return "", ""
		}
	}

	arg = strings.TrimPrefix(arg, "@")

	return ResolveJIDString(arg)
}

func ResolveJIDString(s string) (phone, lid string) {
	if s == "" {
		return "", ""
	}

	var jid types.JID
	if strings.Contains(s, "@") {
		parsed, err := types.ParseJID(s)
		if err != nil {
			return "", ""
		}

		parsed.Device = 0
		jid = parsed
	} else {

		s = strings.TrimPrefix(s, "+")
		jid = types.NewJID(s, types.DefaultUserServer)
	}

	switch jid.Server {
	case types.DefaultUserServer:
		phone = jid.User
		lid = GetAltID(jid.String())
	case types.HiddenUserServer:
		lid = jid.User
		phone = GetAltID(jid.String())
	}
	return
}

func SenderKey(evt *events.Message) string {
	if alt := evt.Info.SenderAlt; alt.Server == types.DefaultUserServer && alt.User != "" {
		return alt.String()
	}
	return evt.Info.Sender.String()
}

func FindParticipant(participants []types.GroupParticipant, phone, lid string) *types.GroupParticipant {
	for i := range participants {
		p := &participants[i]
		if phone != "" && (p.JID.User == phone || p.PhoneNumber.User == phone) {
			return p
		}
		if lid != "" && (p.JID.User == lid || p.LID.User == lid) {
			return p
		}
	}
	return nil
}

func BotIsAdmin(participants []types.GroupParticipant, phone, user string) bool {
	p := FindParticipant(participants, phone, user)
	if p == nil {
		return false
	}
	return p.IsAdmin || p.IsSuperAdmin
}

func IsAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
