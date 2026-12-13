package owner

import (
	"auric/plugins/core"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func ensureMentionTables() error {
	if core.SettingsDB == nil {
		return errors.New("database not initialized")
	}
	if _, err := core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS bot_kv (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		return err
	}
	_, err := core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS seen_dms (
		user_jid TEXT PRIMARY KEY,
		seen_at  INTEGER NOT NULL
	)`)
	return err
}

const mentionTextKey = "mention_text"

var (
	mentionMu     sync.RWMutex
	mentionText   string
	mentionLoaded bool
)

func getMentionText() string {
	mentionMu.RLock()
	if mentionLoaded {
		defer mentionMu.RUnlock()
		return mentionText
	}
	mentionMu.RUnlock()

	mentionMu.Lock()
	defer mentionMu.Unlock()
	if mentionLoaded {
		return mentionText
	}
	mentionLoaded = true
	if core.SettingsDB != nil {
		_ = ensureMentionTables()
		var v string
		if err := core.SettingsDB.QueryRow(
			`SELECT value FROM bot_kv WHERE key=?`, mentionTextKey,
		).Scan(&v); err == nil {
			mentionText = v
		}
	}
	return mentionText
}

func setMentionText(text string) error {
	if err := ensureMentionTables(); err != nil {
		return err
	}
	if _, err := core.SettingsDB.Exec(
		`INSERT INTO bot_kv (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		mentionTextKey, text); err != nil {
		return err
	}
	mentionMu.Lock()
	mentionText = text
	mentionLoaded = true
	mentionMu.Unlock()
	return nil
}

func clearMentionText() error {
	if err := ensureMentionTables(); err != nil {
		return err
	}
	if _, err := core.SettingsDB.Exec(
		`DELETE FROM bot_kv WHERE key=?`, mentionTextKey); err != nil {
		return err
	}
	mentionMu.Lock()
	mentionText = ""
	mentionLoaded = true
	mentionMu.Unlock()
	return nil
}

func hasSeenDM(userJID string) bool {
	if err := ensureMentionTables(); err != nil {
		return false
	}
	var n int
	err := core.SettingsDB.QueryRow(
		`SELECT COUNT(*) FROM seen_dms WHERE user_jid=?`, userJID,
	).Scan(&n)
	return err == nil && n > 0
}

func markSeenDM(userJID string) {
	if err := ensureMentionTables(); err != nil {
		return
	}
	_, _ = core.SettingsDB.Exec(
		`INSERT INTO seen_dms (user_jid, seen_at) VALUES (?, ?)
		 ON CONFLICT(user_jid) DO NOTHING`, userJID, time.Now().Unix())
}

func messageContextInfos(msg *waProto.Message) []*waProto.ContextInfo {
	var out []*waProto.ContextInfo
	if msg == nil {
		return out
	}
	if m := msg.GetExtendedTextMessage(); m != nil {
		out = append(out, m.GetContextInfo())
	}
	if m := msg.GetImageMessage(); m != nil {
		out = append(out, m.GetContextInfo())
	}
	if m := msg.GetVideoMessage(); m != nil {
		out = append(out, m.GetContextInfo())
	}
	if m := msg.GetDocumentMessage(); m != nil {
		out = append(out, m.GetContextInfo())
	}
	if m := msg.GetStickerMessage(); m != nil {
		out = append(out, m.GetContextInfo())
	}
	return out
}

func jidUser(s string) string {
	if j, err := types.ParseJID(s); err == nil {
		return j.User
	}
	return s
}

func mentionsBot(mentioned []string, quotedParticipant string, botUser string) bool {
	if botUser == "" {
		return false
	}
	for _, m := range mentioned {
		if jidUser(m) == botUser {
			return true
		}
	}
	if quotedParticipant != "" && jidUser(quotedParticipant) == botUser {
		return true
	}
	return false
}

func isBotMentioned(client *whatsmeow.Client, evt *events.Message) bool {
	if client == nil || client.Store == nil || client.Store.ID == nil {
		return false
	}
	botUser := client.Store.ID.User
	for _, ci := range messageContextInfos(evt.Message) {
		if ci == nil {
			continue
		}
		var quoted string
		if ci.GetQuotedMessage() != nil {
			quoted = ci.GetParticipant()
		}
		if mentionsBot(ci.GetMentionedJID(), quoted, botUser) {
			return true
		}
	}
	return false
}

func handleMentionAndDM(client *whatsmeow.Client, evt *events.Message) {
	core.NoteSchedulerClient(client)
	if evt.Info.IsFromMe {
		return
	}

	if evt.Info.Chat.Server == types.GroupServer {
		if core.BotSettings.IsBanned(evt.Info.Sender.User) {
			return
		}
		text := core.ExtractText(evt)
		if _, _, _, ok := core.ParseCommand(text, core.BotSettings.GetPrefixes()); ok {
			return
		}
		if reply := getMentionText(); reply != "" && isBotMentioned(client, evt) {
			_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
				&waProto.Message{Conversation: proto.String(reply)})
		}
		return
	}

	if evt.Info.Chat == types.StatusBroadcastJID {
		return
	}
	text := strings.TrimSpace(core.ExtractText(evt))
	if text == "" {
		return
	}
	if _, _, _, ok := core.ParseCommand(text, core.BotSettings.GetPrefixes()); ok {
		return
	}
	userJID := evt.Info.Sender.String()
	if hasSeenDM(userJID) {
		return
	}
	markSeenDM(userJID)
	prefix := "."
	if p := core.BotSettings.GetPrefixes(); len(p) > 0 && p[0] != "" {
		prefix = p[0]
	}
	greeting := fmt.Sprintf(core.T().MentionGreeting, prefix)
	_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
		&waProto.Message{Conversation: proto.String(greeting)})
}

func init() {
	core.RegisterModerationHook(handleMentionAndDM)

	core.Register(&core.Command{
		Pattern:  "setmention",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			text := strings.TrimSpace(ctx.Text)
			if text == "" {
				ctx.Reply(core.T().SetMentionUsage)
				return nil
			}
			if len(text) > 1000 {
				ctx.Reply(core.T().MentionTooLong)
				return nil
			}
			if err := setMentionText(text); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(core.T().MentionSaved)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "delmention",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			if err := clearMentionText(); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(core.T().MentionRemoved)
			return nil
		},
	})
}
