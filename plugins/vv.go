package plugins

import (
	"context"
	"fmt"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	Register(&Command{
		Pattern:  "vv",
		IsSudo:   true,
		Category: "owner",
		Func:     vvCmd,
	})
}

const (
	vvStageDownload    = "download"
	vvStageUpload      = "upload"
	vvStageUnsupported = "unsupported"
)

func rebuildViewOnceMedia(client *whatsmeow.Client, img *waProto.ImageMessage, vid *waProto.VideoMessage, aud *waProto.AudioMessage) (*waProto.Message, string, error) {
	if img != nil {
		data, err := client.Download(context.Background(), img)
		if err != nil {
			return nil, vvStageDownload, err
		}
		uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaImage)
		if err != nil {
			return nil, vvStageUpload, err
		}
		return &waProto.Message{
			ImageMessage: &waProto.ImageMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(data))),
				Mimetype:      img.Mimetype,
				Caption:       img.Caption,
				Width:         img.Width,
				Height:        img.Height,
				JPEGThumbnail: img.JPEGThumbnail,
			},
		}, "", nil
	}

	if vid != nil {
		data, err := client.Download(context.Background(), vid)
		if err != nil {
			return nil, vvStageDownload, err
		}
		uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaVideo)
		if err != nil {
			return nil, vvStageUpload, err
		}
		return &waProto.Message{
			VideoMessage: &waProto.VideoMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(data))),
				Mimetype:      vid.Mimetype,
				Caption:       vid.Caption,
				Seconds:       vid.Seconds,
				Width:         vid.Width,
				Height:        vid.Height,
				JPEGThumbnail: vid.JPEGThumbnail,
			},
		}, "", nil
	}

	if aud != nil {
		data, err := client.Download(context.Background(), aud)
		if err != nil {
			return nil, vvStageDownload, err
		}
		uploaded, err := client.Upload(context.Background(), data, whatsmeow.MediaAudio)
		if err != nil {
			return nil, vvStageUpload, err
		}
		return &waProto.Message{
			AudioMessage: &waProto.AudioMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uint64(len(data))),
				Mimetype:      aud.Mimetype,
				PTT:           aud.PTT,
				Seconds:       aud.Seconds,
				Waveform:      aud.Waveform,
			},
		}, "", nil
	}

	return nil, vvStageUnsupported, nil
}

func lookupCachedMessage(id string) *waProto.Message {
	if id == "" {
		return nil
	}
	msgCache.RLock()
	defer msgCache.RUnlock()
	if cached, ok := msgCache.m[id]; ok {
		return cached.msg.Message
	}
	return nil
}

func resolveRevealMedia(quoted *waProto.Message, stanzaID string) (vvMedia, bool) {

	if _, media, ok := getVV(stanzaID); ok {
		return media, true
	}
	if cached := lookupCachedMessage(stanzaID); cached != nil {
		if media, ok := extractViewOnceMedia(cached, false); ok {
			return media, true
		}
	}
	if media, ok := getStoredViewOnceMedia(stanzaID); ok {
		return media, true
	}
	return extractViewOnceMedia(quoted, false)
}

func resolveVVDownload(quoted *waProto.Message, stanzaID string) (vvMedia, bool) {
	if media, ok := extractViewOnceMedia(quoted, false); ok && vvMediaHasMediaKey(media) {
		return media, true
	}
	return resolveRevealMediaWithKey(quoted, stanzaID)
}

func resolveRevealMediaWithKey(quoted *waProto.Message, stanzaID string) (vvMedia, bool) {
	if media, ok := resolveRevealMedia(quoted, stanzaID); ok && vvMediaHasMediaKey(media) {
		return media, true
	}
	if media, ok := getStoredViewOnceMedia(stanzaID); ok && vvMediaHasMediaKey(media) {
		return media, true
	}
	return vvMedia{}, false
}

func rebuildViewOnceWithFallback(client *whatsmeow.Client, media vvMedia, stanzaID string) (*waProto.Message, string, error) {
	msg, stage, err := rebuildViewOnceMedia(client, media.img, media.vid, media.aud)
	if err == nil && msg != nil {
		return msg, stage, nil
	}
	if stored, ok := getStoredViewOnceMedia(stanzaID); ok {
		return rebuildViewOnceMedia(client, stored.img, stored.vid, stored.aud)
	}
	return msg, stage, err
}

func vvCmd(ctx *Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		ctx.Reply(T().VVUsage)
		return nil
	}

	media, ok := resolveVVDownload(ci.GetQuotedMessage(), ci.GetStanzaID())
	if !ok {
		ctx.Reply(T().VVUnsupported)
		return nil
	}
	msg, stage, err := rebuildViewOnceWithFallback(ctx.Client, media, ci.GetStanzaID())
	if err != nil {
		switch stage {
		case vvStageDownload:
			ctx.Reply(fmt.Sprintf(T().VvDownloadFailed, err.Error()))
		case vvStageUpload:
			ctx.Reply(T().VVFailed)
		}
		return nil
	}
	if msg == nil {
		ctx.Reply(T().VVUnsupported)
		return nil
	}

	to := ctx.Event.Info.Chat
	id := ctx.Client.GenerateMessageID()
	enqueueSend(sendTask{
		client: ctx.Client,
		to:     to,
		msg:    msg,
		id:     id,
	})
	return nil
}
