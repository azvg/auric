package plugins

import (
	"sync"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type vvEntry struct {
	msg   *waProto.Message
	media VVMedia
	at    time.Time
}

var (
	vvStore   = map[types.MessageID]*vvEntry{}
	vvStoreMu sync.RWMutex
)

func SaveVV(id types.MessageID, msg *waProto.Message, media VVMedia) {
	if id == "" || msg == nil {
		return
	}
	vvStoreMu.Lock()
	defer vvStoreMu.Unlock()
	vvStore[id] = &vvEntry{msg: msg, media: media, at: time.Now()}
	if len(vvStore) > 100 {
		for k, v := range vvStore {
			if time.Since(v.at) > time.Hour {
				delete(vvStore, k)
			}
		}
	}
}

func GetVV(id string) (*waProto.Message, VVMedia, bool) {
	if id == "" {
		return nil, VVMedia{}, false
	}
	vvStoreMu.RLock()
	defer vvStoreMu.RUnlock()
	e, ok := vvStore[types.MessageID(id)]
	if !ok {
		return nil, VVMedia{}, false
	}
	return e.msg, e.media, true
}

func saveIncomingVV(evt *events.Message) {
	media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		return
	}
	SaveVV(evt.Info.ID, evt.Message, media)
}

type VVMedia struct {
	Img *waProto.ImageMessage
	Vid *waProto.VideoMessage
	Aud *waProto.AudioMessage
}

func ExtractViewOnceMedia(msg *waProto.Message, isViewOnce bool) (VVMedia, bool) {
	inner := UnwrapForwardable(msg)
	wrapped := inner != msg
	if img := inner.GetImageMessage(); img != nil && (wrapped || isViewOnce || img.GetViewOnce()) {
		return VVMedia{Img: img}, true
	}
	if vid := inner.GetVideoMessage(); vid != nil && (wrapped || isViewOnce || vid.GetViewOnce()) {
		return VVMedia{Vid: vid}, true
	}
	if aud := inner.GetAudioMessage(); aud != nil && (wrapped || isViewOnce || aud.GetViewOnce()) {
		return VVMedia{Aud: aud}, true
	}
	return VVMedia{}, false
}

func isViewOnceWrapper(msg *waProto.Message) bool {
	if msg == nil {
		return false
	}
	if msg.GetViewOnceMessage() != nil ||
		msg.GetViewOnceMessageV2() != nil ||
		msg.GetViewOnceMessageV2Extension() != nil {
		return true
	}
	if ephem := msg.GetEphemeralMessage(); ephem != nil {
		return isViewOnceWrapper(ephem.GetMessage())
	}
	if doc := msg.GetDocumentWithCaptionMessage(); doc != nil {
		return isViewOnceWrapper(doc.GetMessage())
	}
	return false
}

func detectLiveViewOnceMedia(msg *waProto.Message, isViewOnce bool) (VVMedia, bool) {
	inner := UnwrapForwardable(msg)
	wrapped := isViewOnceWrapper(msg)
	if img := inner.GetImageMessage(); img != nil && (wrapped || isViewOnce || img.GetViewOnce()) {
		return VVMedia{Img: img}, true
	}
	if vid := inner.GetVideoMessage(); vid != nil && (wrapped || isViewOnce || vid.GetViewOnce()) {
		return VVMedia{Vid: vid}, true
	}
	if aud := inner.GetAudioMessage(); aud != nil && (wrapped || isViewOnce || aud.GetViewOnce()) {
		return VVMedia{Aud: aud}, true
	}
	return VVMedia{}, false
}

func DetectViewOnceFromEvent(evt *events.Message) (VVMedia, bool) {
	if media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce); ok {
		return media, true
	}
	if evt.RawMessage != nil && evt.RawMessage != evt.Message {
		if media, ok := detectLiveViewOnceMedia(evt.RawMessage, evt.IsViewOnce); ok {
			return media, true
		}
	}
	return VVMedia{}, false
}

func VVMediaKind(media VVMedia) string {
	switch {
	case media.Img != nil:
		return "image"
	case media.Vid != nil:
		return "video"
	case media.Aud != nil:
		return "audio"
	default:
		return "none"
	}
}

func VVMediaHasDownloadInfo(media VVMedia) bool {
	switch {
	case media.Img != nil:
		return media.Img.GetDirectPath() != "" && len(media.Img.GetMediaKey()) > 0
	case media.Vid != nil:
		return media.Vid.GetDirectPath() != "" && len(media.Vid.GetMediaKey()) > 0
	case media.Aud != nil:
		return media.Aud.GetDirectPath() != "" && len(media.Aud.GetMediaKey()) > 0
	default:
		return false
	}
}

func VVMediaHasMediaKey(media VVMedia) bool {
	switch {
	case media.Img != nil:
		return len(media.Img.GetMediaKey()) > 0
	case media.Vid != nil:
		return len(media.Vid.GetMediaKey()) > 0
	case media.Aud != nil:
		return len(media.Aud.GetMediaKey()) > 0
	default:
		return false
	}
}
