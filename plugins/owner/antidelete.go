package owner

import (
	"auric/plugins/core"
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

	core.Register(&core.Command{
		Pattern:  "delete",
		IsSudo:   true,
		Category: "owner",
		Func:     antidelCmd,
	})
}

func antidelCmd(ctx *core.Context) error {
	arg := strings.TrimSpace(ctx.Text)
	if arg == "off" {
		core.SetAntiDeleteState(false, "")
		core.BotSettings.SetAntiDelete(false)
		core.BotSettings.SetAntiDeleteJID("")
		core.SaveSettings()
		ctx.Reply(core.T().AntiDelOff)
		return nil
	}
	if arg == "" {
		status := "off"
		if enabled, _ := core.GetAntiDeleteState(); enabled {
			status = "on"
		}
		ctx.Reply(fmt.Sprintf(core.T().AntiDelStatus, status))
		return nil
	}
	if arg == "p" {
		core.SetAntiDeleteState(true, ctx.Event.Info.Chat.String())
	} else {
		core.SetAntiDeleteState(true, arg)
	}
	_, jid := core.GetAntiDeleteState()
	core.BotSettings.SetAntiDelete(true)
	core.BotSettings.SetAntiDeleteJID(jid)
	core.SaveSettings()
	ctx.Reply(fmt.Sprintf(core.T().AntiDelOn, jid))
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
	enabled, antiDeleteJID := core.GetAntiDeleteState()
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
	header := fmt.Sprintf(core.T().AntiDelHeader, cached.msg.Info.Sender.User)
	m := cached.msg.Message
	ctxInfo := makeContextInfo(cached)

	go func() {
		text := core.ExtractText(cached.msg)
		if text != "" {
			fullText := header + "\n\n" + text
			id := client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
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
				ID: id,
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
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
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
				ID: id,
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
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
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
				ID: id,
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
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text:        proto.String(header),
						ContextInfo: ctxInfo,
					},
				},
				ID: hid,
			})
			orig := m.GetAudioMessage()
			id := client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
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
				ID: id,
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
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
					ExtendedTextMessage: &waProto.ExtendedTextMessage{
						Text:        proto.String(header),
						ContextInfo: ctxInfo,
					},
				},
				ID: hid,
			})
			orig := m.GetStickerMessage()
			id := client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{
				Client: client,
				To:     targetJID,
				Msg: &waProto.Message{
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
				ID: id,
			})
		}
	}()
}

func GetAntiDeleteEnabled() bool {
	enabled, _ := core.GetAntiDeleteState()
	return enabled
}

func SetAntiDeleteEnabled(v bool) {
	_, jid := core.GetAntiDeleteState()
	core.SetAntiDeleteState(v, jid)
}

func init() {
	core.RegisterMessageHook(func(client *whatsmeow.Client, evt *events.Message) { CacheMessage(evt) })
	core.RegisterMessageHook(HandleAntiDelete)
}
