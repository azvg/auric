package plugins

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var autoViewStatus atomic.Bool

var (
	statusViewCfgMu  sync.RWMutex
	statusForwardJID string
	statusNoDL       bool
	statusExceptView []string
	statusOnlyView   []string
)

func getStatusViewConfig() (forwardJID string, noDL bool, exceptView, onlyView []string) {
	statusViewCfgMu.RLock()
	defer statusViewCfgMu.RUnlock()
	return statusForwardJID, statusNoDL, statusExceptView, statusOnlyView
}

func setStatusViewConfig(forwardJID string, noDL bool, exceptView, onlyView []string) {
	statusViewCfgMu.Lock()
	defer statusViewCfgMu.Unlock()
	statusForwardJID, statusNoDL, statusExceptView, statusOnlyView = forwardJID, noDL, exceptView, onlyView
}

var statusViewEmojis = []string{"❤️", "🪻", "🤍", "🎐", "🌸", "💫"}

func statusHelp() string {
	status := "off"
	if autoViewStatus.Load() {
		status = "on"
		forwardJID, noDL, _, _ := getStatusViewConfig()
		if forwardJID != "" {
			status = fmt.Sprintf(T().StatusForwarding, forwardJID)
		}
		if noDL {
			status += " (no-dl)"
		}
	}
	return fmt.Sprintf(T().StatusInfo, status)
}

func init() {
	Register(&Command{
		Pattern:  "status",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			arg := strings.TrimSpace(ctx.Text)
			lower := strings.ToLower(arg)

			forwardJID, noDL, exceptView, onlyView := getStatusViewConfig()
			enabled := autoViewStatus.Load()

			switch {
			case lower == "on":
				enabled = true
				forwardJID = ""
				BotSettings.SetAutoStatusView(true)
				SaveSettings()
				ctx.Reply(T().StatusEnabled)

			case lower == "off":
				enabled = false
				forwardJID = ""
				noDL = false
				exceptView = nil
				onlyView = nil
				BotSettings.SetAutoStatusView(false)
				SaveSettings()
				ctx.Reply(T().StatusDisabled)

			case lower == "no-dl":
				enabled = true
				noDL = true
				ctx.Reply(T().StatusNoDL)

			case lower == "reset":
				exceptView = nil
				onlyView = nil
				noDL = false
				ctx.Reply(T().StatusReset)

			case strings.HasPrefix(lower, "except-view "):
				jids := strings.Split(strings.TrimPrefix(arg, "except-view "), ",")
				exceptView = nil
				for _, j := range jids {
					j = strings.TrimSpace(j)
					if j != "" {
						if !strings.Contains(j, "@") {
							j = j + "@s.whatsapp.net"
						}
						exceptView = append(exceptView, j)
					}
				}
				enabled = true
				ctx.Reply(fmt.Sprintf(T().StatusSkip, len(exceptView)))

			case strings.HasPrefix(lower, "only-view "):
				jids := strings.Split(strings.TrimPrefix(arg, "only-view "), ",")
				onlyView = nil
				for _, j := range jids {
					j = strings.TrimSpace(j)
					if j != "" {
						if !strings.Contains(j, "@") {
							j = j + "@s.whatsapp.net"
						}
						onlyView = append(onlyView, j)
					}
				}
				enabled = true
				ctx.Reply(fmt.Sprintf(T().StatusOnly, len(onlyView)))

			case len(arg) > 5:

				jid := arg
				if !strings.Contains(jid, "@") {

					if len(jid) > 15 {
						jid = jid + "@g.us"
					} else {
						jid = jid + "@s.whatsapp.net"
					}
				}
				enabled = true
				forwardJID = jid
				ctx.Reply(fmt.Sprintf(T().StatusFwdTo, jid))

			default:
				ctx.Reply(statusHelp())
				return nil
			}
			autoViewStatus.Store(enabled)
			setStatusViewConfig(forwardJID, noDL, exceptView, onlyView)
			return nil
		},
	})
}

var statusReactMu sync.Mutex

func sendStatusReaction(client *whatsmeow.Client, poster types.JID, msg *waProto.Message) (string, error) {
	if client.Store.ID == nil {
		return "", fmt.Errorf("not logged in")
	}
	statusReactMu.Lock()
	defer statusReactMu.Unlock()
	ownID := client.Store.ID.ToNonAD()
	mode := types.AddressingModePN
	if poster.Server == types.HiddenUserServer {
		ownID = client.DangerousInternals().GetOwnLID().ToNonAD()
		mode = types.AddressingModeLID
	}
	send := reflect.ValueOf(client.DangerousInternals()).MethodByName("SendGroup")
	if !send.IsValid() {
		return "", fmt.Errorf("SendGroup unavailable")
	}
	extra := reflect.New(send.Type().In(7)).Elem()
	modeField := extra.FieldByName("addressingMode")
	reflect.NewAt(modeField.Type(), unsafe.Pointer(modeField.UnsafeAddr())).Elem().Set(reflect.ValueOf(mode))
	var ctx context.Context = context.Background()
	id := client.GenerateMessageID()
	respChan := client.DangerousInternals().WaitResponse(id)
	out := send.Call([]reflect.Value{
		reflect.ValueOf(&ctx).Elem(),
		reflect.ValueOf(ownID),
		reflect.ValueOf(types.StatusBroadcastJID),
		reflect.ValueOf([]types.JID{poster.ToNonAD(), ownID}),
		reflect.ValueOf(id),
		reflect.ValueOf(msg),
		reflect.ValueOf(&whatsmeow.MessageDebugTimings{}),
		extra,
	})
	phash, _ := out[0].Interface().(string)
	if err, _ := out[2].Interface().(error); err != nil {
		client.DangerousInternals().CancelResponse(id, respChan)
		return "", err
	}
	select {
	case respNode := <-respChan:
		return describeAck(respNode, phash), nil
	case <-time.After(20 * time.Second):
		client.DangerousInternals().CancelResponse(id, respChan)
		return "ack timeout", nil
	}
}

func describeAck(node *waBinary.Node, sentPHash string) string {
	if node == nil {
		return "ack nil"
	}
	ag := node.AttrGetter()
	info := "ack tag=" + node.Tag
	if code := ag.Int("error"); code != 0 {
		info += fmt.Sprintf(" error=%d", code)
	}
	if errNode, ok := node.GetOptionalChildByTag("error"); ok {
		eag := errNode.AttrGetter()
		info += fmt.Sprintf(" errnode code=%s text=%s", eag.OptionalString("code"), eag.OptionalString("text"))
	}
	ackPHash := ag.OptionalString("phash")
	switch {
	case ackPHash == "":
		info += " phash=none"
	case ackPHash == sentPHash:
		info += " phash=match"
	default:
		info += " phash=mismatch"
	}
	return info
}

func HandleAutoView(client *whatsmeow.Client, evt *events.Message) {
	if !autoViewStatus.Load() || evt.Info.IsFromMe {
		return
	}

	forwardJID, noDL, exceptView, onlyView := getStatusViewConfig()
	senderJID := evt.Info.Sender.String()

	if len(onlyView) > 0 {
		found := false
		for _, j := range onlyView {
			if j == senderJID || strings.HasPrefix(senderJID, strings.TrimSuffix(j, "@s.whatsapp.net")) {
				found = true
				break
			}
		}
		if !found {
			return
		}
	}

	for _, j := range exceptView {
		if j == senderJID || strings.HasPrefix(senderJID, strings.TrimSuffix(j, "@s.whatsapp.net")) {
			return
		}
	}

	client.MarkRead(context.Background(), []types.MessageID{evt.Info.ID}, time.Now(), evt.Info.Chat, evt.Info.Sender, types.ReceiptTypeRead)

	if len(statusViewEmojis) > 0 {
		poster := evt.Info.Sender
		emojiIdx := time.Now().UnixNano() % int64(len(statusViewEmojis))
		emoji := statusViewEmojis[emojiIdx]
		reactMsg := client.BuildReaction(evt.Info.Chat, poster, evt.Info.ID, emoji)
		ack, err := sendStatusReaction(client, poster, reactMsg)
		result := ack
		if err != nil {
			result = err.Error()
			fmt.Fprintf(os.Stderr, "[Status] react failed: %v\n", err)
		}
		if client.Store.ID != nil {
			debug := fmt.Sprintf("Status react debug\nposter: %s\nemoji: %s\nresult: %s", poster.String(), emoji, result)
			client.SendMessage(context.Background(), client.Store.ID.ToNonAD(), &waProto.Message{Conversation: proto.String(debug)})
		}
	}

	if forwardJID == "" || noDL {
		return
	}

	targetJID, err := types.ParseJID(forwardJID)
	if err != nil {
		return
	}

	m := evt.Message
	senderName := evt.Info.PushName
	if senderName == "" {
		senderName = evt.Info.Sender.User
	}

	go func() {
		contextInfo := &waProto.ContextInfo{
			StanzaID:    proto.String(evt.Info.ID),
			Participant: proto.String(evt.Info.Sender.String()),
			RemoteJID:   proto.String(evt.Info.Chat.String()),
			QuotedMessage: &waProto.Message{
				Conversation: proto.String(senderName + " • Status"),
			},
			ForwardingScore: proto.Uint32(1),
			IsForwarded:     proto.Bool(true),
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
			enqueueSend(sendTask{client: client, to: targetJID, msg: &waProto.Message{ImageMessage: &waProto.ImageMessage{
				URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
				MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256: uploaded.FileSHA256, FileLength: orig.FileLength,
				Mimetype: orig.Mimetype, Caption: orig.Caption,
				ContextInfo: contextInfo,
			}}, id: id})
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
			enqueueSend(sendTask{client: client, to: targetJID, msg: &waProto.Message{VideoMessage: &waProto.VideoMessage{
				URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
				MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256: uploaded.FileSHA256, FileLength: orig.FileLength,
				Mimetype: orig.Mimetype, Caption: orig.Caption,
				ContextInfo: contextInfo,
			}}, id: id})
			return
		}

		text := extractText(evt)
		if text != "" {
			id := client.GenerateMessageID()
			enqueueSend(sendTask{client: client, to: targetJID, msg: &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: contextInfo,
			}}, id: id})
		}
	}()
}
