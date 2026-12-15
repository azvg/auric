package group

import (
	"auric/plugins/core"
	"fmt"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var pdmOnce sync.Once

func pdmTable() {
	pdmOnce.Do(func() {
		if core.SettingsDB != nil {
			core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS pdm_settings (chat_jid TEXT PRIMARY KEY, enabled INTEGER NOT NULL DEFAULT 0)`)
		}
	})
}

func pdmEnabled(chatJID string) bool {
	pdmTable()
	if core.SettingsDB == nil {
		return false
	}
	var enabled int
	err := core.SettingsDB.QueryRow(`SELECT enabled FROM pdm_settings WHERE chat_jid = ?`, chatJID).Scan(&enabled)
	return err == nil && enabled == 1
}

func init() {
	core.Register(&core.Command{
		Pattern:  "approval",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func:     pdmCmd,
	})
	core.RegisterGroupInfoHook(HandlePDMJoin)
}

func pdmCmd(ctx *core.Context) error {
	pdmTable()
	arg := ""
	if len(ctx.Args) > 0 {
		arg = strings.ToLower(ctx.Args[0])
	}
	if arg != "on" && arg != "off" {
		ctx.Reply(core.T().PDMUsage)
		return nil
	}
	enabled := 0
	if arg == "on" {
		enabled = 1
	}
	if core.SettingsDB != nil {
		core.SettingsDB.Exec(`INSERT INTO pdm_settings (chat_jid, enabled) VALUES (?, ?) ON CONFLICT(chat_jid) DO UPDATE SET enabled = excluded.enabled`, ctx.Event.Info.Chat.String(), enabled)
	}
	if enabled == 1 {
		ctx.Reply(core.T().PDMOn)
	} else {
		ctx.Reply(core.T().PDMOff)
	}
	return nil
}

func HandlePDMJoin(client *whatsmeow.Client, evt *events.GroupInfo) {
	if len(evt.Join) == 0 || evt.Sender == nil {
		return
	}
	if !pdmEnabled(evt.JID.String()) {
		return
	}
	admin := evt.Sender.ToNonAD()
	if evt.SenderPN != nil {
		admin = evt.SenderPN.ToNonAD()
	}
	for _, joined := range evt.Join {
		member := joined.ToNonAD()
		if member.User == admin.User {
			continue
		}
		text := fmt.Sprintf(core.T().PDMApproved, "@"+admin.User, "@"+member.User)
		core.EnqueueSend(core.SendTask{
			Client: client,
			To:     evt.JID,
			Msg: &waProto.Message{
				ExtendedTextMessage: &waProto.ExtendedTextMessage{
					Text: proto.String(text),
					ContextInfo: &waProto.ContextInfo{
						MentionedJID: []string{admin.String(), member.String()},
					},
				},
			},
			ID: client.GenerateMessageID(),
		})
	}
}
