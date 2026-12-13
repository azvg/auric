package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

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

func statusHelp() string {
	status := "off"
	if core.AutoViewStatus.Load() {
		status = "on"
		forwardJID, noDL, _, _ := getStatusViewConfig()
		if forwardJID != "" {
			status = fmt.Sprintf(core.T().StatusForwarding, forwardJID)
		}
		if noDL {
			status += " (no-dl)"
		}
	}
	return fmt.Sprintf(core.T().StatusInfo, status)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "status",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			arg := strings.TrimSpace(ctx.Text)
			lower := strings.ToLower(arg)

			forwardJID, noDL, exceptView, onlyView := getStatusViewConfig()
			enabled := core.AutoViewStatus.Load()

			switch {
			case lower == "on":
				enabled = true
				forwardJID = ""
				core.BotSettings.SetAutoStatusView(true)
				core.SaveSettings()
				ctx.Reply(core.T().StatusEnabled)

			case lower == "off":
				enabled = false
				forwardJID = ""
				noDL = false
				exceptView = nil
				onlyView = nil
				core.BotSettings.SetAutoStatusView(false)
				core.SaveSettings()
				ctx.Reply(core.T().StatusDisabled)

			case lower == "no-dl":
				enabled = true
				noDL = true
				ctx.Reply(core.T().StatusNoDL)

			case lower == "reset":
				exceptView = nil
				onlyView = nil
				noDL = false
				ctx.Reply(core.T().StatusReset)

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
				ctx.Reply(fmt.Sprintf(core.T().StatusSkip, len(exceptView)))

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
				ctx.Reply(fmt.Sprintf(core.T().StatusOnly, len(onlyView)))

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
				ctx.Reply(fmt.Sprintf(core.T().StatusFwdTo, jid))

			default:
				ctx.Reply(statusHelp())
				return nil
			}
			core.AutoViewStatus.Store(enabled)
			setStatusViewConfig(forwardJID, noDL, exceptView, onlyView)
			return nil
		},
	})
}

var statusReactMu sync.Mutex

func sendStatusReaction(client *whatsmeow.Client, poster types.JID, msg *waProto.Message) error {
	if client.Store.ID == nil {
		return fmt.Errorf("not logged in")
	}
	statusReactMu.Lock()
	defer statusReactMu.Unlock()
	ownID := client.Store.ID.ToNonAD()
	if poster.Server == types.HiddenUserServer {
		ownID = client.DangerousInternals().GetOwnLID().ToNonAD()
	}
	send := reflect.ValueOf(client.DangerousInternals()).MethodByName("SendGroup")
	if !send.IsValid() {
		return fmt.Errorf("SendGroup unavailable")
	}
	extra := reflect.New(send.Type().In(7)).Elem()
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
	if err, _ := out[2].Interface().(error); err != nil {
		client.DangerousInternals().CancelResponse(id, respChan)
		return err
	}
	select {
	case respNode := <-respChan:
		if code := respNode.AttrGetter().Int("error"); code != 0 {
			return fmt.Errorf("server rejected reaction: %d", code)
		}
		return nil
	case <-time.After(20 * time.Second):
		client.DangerousInternals().CancelResponse(id, respChan)
		return fmt.Errorf("reaction ack timeout")
	}
}

func HandleAutoView(client *whatsmeow.Client, evt *events.Message) {
	if !core.AutoViewStatus.Load() || evt.Info.IsFromMe {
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

	if len(core.StatusViewEmojis) > 0 {
		poster := evt.Info.Sender
		emojiIdx := time.Now().UnixNano() % int64(len(core.StatusViewEmojis))
		emoji := core.StatusViewEmojis[emojiIdx]
		reactMsg := client.BuildReaction(evt.Info.Chat, poster, evt.Info.ID, emoji)
		if err := sendStatusReaction(client, poster, reactMsg); err != nil {
			fmt.Fprintf(os.Stderr, "[Status] react failed: %v\n", err)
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
			core.EnqueueSend(core.SendTask{Client: client, To: targetJID, Msg: &waProto.Message{ImageMessage: &waProto.ImageMessage{
				URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
				MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256: uploaded.FileSHA256, FileLength: orig.FileLength,
				Mimetype: orig.Mimetype, Caption: orig.Caption,
				ContextInfo: contextInfo,
			}}, ID: id})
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
			core.EnqueueSend(core.SendTask{Client: client, To: targetJID, Msg: &waProto.Message{VideoMessage: &waProto.VideoMessage{
				URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath),
				MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256: uploaded.FileSHA256, FileLength: orig.FileLength,
				Mimetype: orig.Mimetype, Caption: orig.Caption,
				ContextInfo: contextInfo,
			}}, ID: id})
			return
		}

		text := core.ExtractText(evt)
		if text != "" {
			id := client.GenerateMessageID()
			core.EnqueueSend(core.SendTask{Client: client, To: targetJID, Msg: &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: contextInfo,
			}}, ID: id})
		}
	}()
}

func init() {
	core.RegisterStatusHook(HandleAutoView)
}
