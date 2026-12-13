package plugins

import (
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func deleteChatMsgs(chatJID string) {
	if settingsDB == nil {
		return
	}
	settingsDB.Exec(`DELETE FROM message_secrets WHERE chat_jid = ?`, chatJID)
}

func deleteUserMsgs(chatJID string, senderJIDs []string) int {
	if settingsDB == nil || len(senderJIDs) == 0 {
		return 0
	}
	placeholders := strings.Repeat("?,", len(senderJIDs))
	placeholders = strings.TrimSuffix(placeholders, ",")
	args := make([]any, 0, len(senderJIDs)+1)
	args = append(args, chatJID)
	for _, jid := range senderJIDs {
		args = append(args, jid)
	}
	res, err := settingsDB.Exec(
		`DELETE FROM message_secrets WHERE chat_jid = ? AND sender_jid IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0
	}
	n, _ := res.RowsAffected()
	return int(n)
}

func HandleMsgsLeaveCleanup(client *whatsmeow.Client, evt *events.GroupInfo) {
	if len(evt.Leave) == 0 {
		return
	}
	chatJID := evt.JID.String()
	var senderJIDs []string
	for _, jid := range evt.Leave {
		senderJIDs = append(senderJIDs, jid.ToNonAD().String())
		if jid.Server == types.DefaultUserServer {
			if alt := GetAltID(jid.String()); alt != "" {
				senderJIDs = append(senderJIDs, alt+"@lid")
			}
		}
	}
	deleteUserMsgs(chatJID, senderJIDs)
}

func init() {
	Register(&Command{
		Pattern:  "reset",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *Context) error {
			arg := strings.ToLower(strings.TrimSpace(ctx.Text))
			chatJID := ctx.Event.Info.Chat.String()
			if arg == "all" {
				deleteChatMsgs(chatJID)
				ctx.Reply(T().ResetAll)
				return nil
			}
			phone, lid := ResolveTarget(ctx, ctx.Text)
			if phone == "" && lid == "" {
				ctx.Reply(menuHeader("reset") + T().ResetUsage)
				return nil
			}
			var senderJIDs []string
			if phone != "" {
				senderJIDs = append(senderJIDs, phone+"@s.whatsapp.net")
			}
			if lid != "" {
				senderJIDs = append(senderJIDs, lid+"@lid")
			}
			deleteUserMsgs(chatJID, senderJIDs)
			display := phone
			if display == "" {
				display = lid
			}
			ctx.Reply(fmt.Sprintf(T().ResetOne, display))
			return nil
		},
	})
}

func init() {
	RegisterGroupInfoHook(HandleMsgsLeaveCleanup)
}
