package plugins

import (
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
	if settingsDB == nil {
		return errors.New("database not initialized")
	}
	if _, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS bot_kv (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		return err
	}
	_, err := settingsDB.Exec(`CREATE TABLE IF NOT EXISTS seen_dms (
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
	if settingsDB != nil {
		_ = ensureMentionTables()
		var v string
		if err := settingsDB.QueryRow(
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
	if _, err := settingsDB.Exec(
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
	if _, err := settingsDB.Exec(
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
	err := settingsDB.QueryRow(
		`SELECT COUNT(*) FROM seen_dms WHERE user_jid=?`, userJID,
	).Scan(&n)
	return err == nil && n > 0
}

func markSeenDM(userJID string) {
	if err := ensureMentionTables(); err != nil {
		return
	}
	_, _ = settingsDB.Exec(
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
	noteSchedulerClient(client)
	if evt.Info.IsFromMe {
		return
	}

	if evt.Info.Chat.Server == types.GroupServer {
		if BotSettings.IsBanned(evt.Info.Sender.User) {
			return
		}
		text := extractText(evt)
		if _, _, _, ok := parseCommand(text, BotSettings.GetPrefixes()); ok {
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
	text := strings.TrimSpace(extractText(evt))
	if text == "" {
		return
	}
	if _, _, _, ok := parseCommand(text, BotSettings.GetPrefixes()); ok {
		return
	}
	userJID := evt.Info.Sender.String()
	if hasSeenDM(userJID) {
		return
	}
	markSeenDM(userJID)
	prefix := "."
	if p := BotSettings.GetPrefixes(); len(p) > 0 && p[0] != "" {
		prefix = p[0]
	}
	greeting := fmt.Sprintf("👋 Hi! I'm Auric, a WhatsApp bot. Send %smenu to see what I can do.", prefix)
	_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
		&waProto.Message{Conversation: proto.String(greeting)})
}

func init() {
	RegisterModerationHook(handleMentionAndDM)

	Register(&Command{
		Pattern:  "setmention",
		IsSudo:   true,
		Category: "settings",
		Func: func(ctx *Context) error {
			text := strings.TrimSpace(ctx.Text)
			if text == "" {
				ctx.Reply("Usage: .setmention <text>\nThis is what I reply when someone mentions me in a group.")
				return nil
			}
			if len(text) > 1000 {
				ctx.Reply("Mention reply is too long (max 1000 characters).")
				return nil
			}
			if err := setMentionText(text); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply("✅ Mention reply saved. I'll send it when someone mentions me in a group.")
			return nil
		},
	})

	Register(&Command{
		Pattern:  "delmention",
		IsSudo:   true,
		Category: "settings",
		Func: func(ctx *Context) error {
			if err := clearMentionText(); err != nil {
				ctx.Reply(fmt.Sprintf(T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply("✅ Mention reply removed. I won't reply to mentions any more.")
			return nil
		},
	})
}
