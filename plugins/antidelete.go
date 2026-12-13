package plugins

import (
	"context"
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

var antiDeleteState struct {
	sync.RWMutex
	enabled bool
	jid     string
}

func getAntiDeleteState() (bool, string) {
	antiDeleteState.RLock()
	defer antiDeleteState.RUnlock()
	return antiDeleteState.enabled, antiDeleteState.jid
}

func setAntiDeleteState(enabled bool, jid string) {
	antiDeleteState.Lock()
	defer antiDeleteState.Unlock()
	antiDeleteState.enabled, antiDeleteState.jid = enabled, jid
}

type cachedMsg struct {
	msg       *events.Message
	expiresAt time.Time
}

const msgCacheMax = 2000

var msgCache = struct {
	sync.RWMutex
	m     map[string]*cachedMsg
	order []string
}{m: make(map[string]*cachedMsg)}

func init() {
	go func() {
		for {
			time.Sleep(5 * time.Minute)
			msgCache.Lock()
			now := time.Now()
			var kept []string
			for _, k := range msgCache.order {
				if v, ok := msgCache.m[k]; ok && now.After(v.expiresAt) {
					delete(msgCache.m, k)
				} else if ok {
					kept = append(kept, k)
				}
			}
			msgCache.order = kept
			msgCache.Unlock()
		}
	}()

	Register(&Command{
		Pattern:  "delete",
		IsSudo:   true,
		Category: "owner",
		Func:     antidelCmd,
	})
}

func antidelCmd(ctx *Context) error {
	arg := strings.TrimSpace(ctx.Text)
	if arg == "off" {
		setAntiDeleteState(false, "")
		BotSettings.SetAntiDelete(false)
		BotSettings.SetAntiDeleteJID("")
		SaveSettings()
		ctx.Reply(T().AntiDelOff)
		return nil
	}
	if arg == "" {
		status := "off"
		if enabled, _ := getAntiDeleteState(); enabled {
			status = "on"
		}
		ctx.Reply(fmt.Sprintf(T().AntiDelStatus, status))
		return nil
	}
	if arg == "p" {
		setAntiDeleteState(true, ctx.Event.Info.Chat.String())
	} else {
		setAntiDeleteState(true, arg)
	}
	_, jid := getAntiDeleteState()
	BotSettings.SetAntiDelete(true)
	BotSettings.SetAntiDeleteJID(jid)
	SaveSettings()
	ctx.Reply(fmt.Sprintf(T().AntiDelOn, jid))
	return nil
}

func CacheMessage(evt *events.Message) {
	if evt.Message == nil {
		return
	}
	if evt.Message.GetProtocolMessage() != nil {
		return
	}
	msgCache.Lock()
	if _, exists := msgCache.m[evt.Info.ID]; !exists {
		msgCache.order = append(msgCache.order, evt.Info.ID)
	}
	msgCache.m[evt.Info.ID] = &cachedMsg{
		msg:       evt,
		expiresAt: time.Now().Add(10 * time.Minute),
	}
	for len(msgCache.m) > msgCacheMax {
		oldest := msgCache.order[0]
		msgCache.order = msgCache.order[1:]
		delete(msgCache.m, oldest)
	}
	msgCache.Unlock()
}

func makeContextInfo(cached *cachedMsg) *waProto.ContextInfo {
	return &waProto.ContextInfo{
		StanzaID:      proto.String(cached.msg.Info.ID),
		Participant:   proto.String(cached.msg.Info.Sender.String()),
		RemoteJID:     proto.String(cached.msg.Info.Chat.String()),
		QuotedMessage: cached.msg.Message,
	}
}

func HandleAntiDelete(client *whatsmeow.Client, evt *events.Message) {
	p := evt.Message.GetProtocolMessage()
	if p == nil {
		return
	}
	if p.GetType() != waProto.ProtocolMessage_REVOKE {
		return
	}
	enabled, antiDeleteJID := getAntiDeleteState()
	if !enabled || antiDeleteJID == "" {
		return
	}

	deletedID := p.GetKey().GetID()

	msgCache.RLock()
	cached, ok := msgCache.m[deletedID]
	msgCache.RUnlock()

	if !ok {
		return
	}

	targetJID, err := types.ParseJID(antiDeleteJID)
	if err != nil {
		return
	}

	senderJID := cached.msg.Info.Sender.String()
	header := fmt.Sprintf(T().AntiDelHeader, cached.msg.Info.Sender.User)
	m := cached.msg.Message
	ctxInfo := makeContextInfo(cached)

	go func() {
		text := ExtractText(cached.msg)
		if text != "" {
			fullText := header + "\n\n" + text
			id := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text: proto.String(fullText),
						ContextInfo: &waProto.ContextInfo{
							StanzaID:        ctxInfo.StanzaID,
							Participant:     ctxInfo.Participant,
							RemoteJID:       ctxInfo.RemoteJID,
							QuotedMessage:   ctxInfo.QuotedMessage,
							ForwardingScore: ctxInfo.ForwardingScore,
							IsForwarded:     ctxInfo.IsForwarded,
							MentionedJID:    []string{senderJID},
						},
					},
				},
				id: id,
			})
			return
		}

		if m.GetImageMessage() != nil {
			data, err := client.Download(context.Background(), m.GetImageMessage())
			if err != nil {
				return
			}
			uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaImage)
			if err != nil {
				return
			}
			orig := m.GetImageMessage()
			id := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					ImageMessage: &waProto.ImageMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    orig.FileLength,
						Mimetype:      orig.Mimetype,
						Caption:       proto.String(header),
						ContextInfo:   ctxInfo,
					},
				},
				id: id,
			})
			return
		}

		if m.GetVideoMessage() != nil {
			data, err := client.Download(context.Background(), m.GetVideoMessage())
			if err != nil {
				return
			}
			uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaVideo)
			if err != nil {
				return
			}
			orig := m.GetVideoMessage()
			id := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					VideoMessage: &waProto.VideoMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    orig.FileLength,
						Mimetype:      orig.Mimetype,
						Caption:       proto.String(header),
						ContextInfo:   ctxInfo,
					},
				},
				id: id,
			})
			return
		}

		if m.GetAudioMessage() != nil {
			data, err := client.Download(context.Background(), m.GetAudioMessage())
			if err != nil {
				return
			}
			uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaAudio)
			if err != nil {
				return
			}
			hid := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text:        proto.String(header),
						ContextInfo: ctxInfo,
					},
				},
				id: hid,
			})
			orig := m.GetAudioMessage()
			id := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					AudioMessage: &waProto.AudioMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    orig.FileLength,
						Mimetype:      orig.Mimetype,
					},
				},
				id: id,
			})
			return
		}

		if m.GetStickerMessage() != nil {
			data, err := client.Download(context.Background(), m.GetStickerMessage())
			if err != nil {
				return
			}
			uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaImage)
			if err != nil {
				return
			}
			hid := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text:        proto.String(header),
						ContextInfo: ctxInfo,
					},
				},
				id: hid,
			})
			orig := m.GetStickerMessage()
			id := client.GenerateMessageID()
			EnqueueSend(SendTask{
				client: client,
				to:     targetJID,
				msg: &waProto.Message{
					StickerMessage: &waProto.StickerMessage{
						URL:           proto.String(uploaded.URL),
						DirectPath:    proto.String(uploaded.DirectPath),
						MediaKey:      uploaded.MediaKey,
						FileEncSHA256: uploaded.FileEncSHA256,
						FileSHA256:    uploaded.FileSHA256,
						FileLength:    orig.FileLength,
						Mimetype:      orig.Mimetype,
					},
				},
				id: id,
			})
		}
	}()
}

func GetAntiDeleteEnabled() bool {
	enabled, _ := getAntiDeleteState()
	return enabled
}

func SetAntiDeleteEnabled(v bool) {
	antiDeleteState.Lock()
	defer antiDeleteState.Unlock()
	antiDeleteState.enabled = v
}

func init() {
	RegisterMessageHook(func(client *whatsmeow.Client, evt *events.Message) { CacheMessage(evt) })
	RegisterMessageHook(HandleAntiDelete)
}
