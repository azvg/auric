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
	media vvMedia
	at    time.Time
}

var (
	vvStore   = map[types.MessageID]*vvEntry{}
	vvStoreMu sync.RWMutex
)

func saveVV(id types.MessageID, msg *waProto.Message, media vvMedia) {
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

func getVV(id string) (*waProto.Message, vvMedia, bool) {
	if id == "" {
		return nil, vvMedia{}, false
	}
	vvStoreMu.RLock()
	defer vvStoreMu.RUnlock()
	e, ok := vvStore[types.MessageID(id)]
	if !ok {
		return nil, vvMedia{}, false
	}
	return e.msg, e.media, true
}

func saveIncomingVV(evt *events.Message) {
	media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		return
	}
	saveVV(evt.Info.ID, evt.Message, media)
}

type vvMedia struct {
	img *waProto.ImageMessage
	vid *waProto.VideoMessage
	aud *waProto.AudioMessage
}

func extractViewOnceMedia(msg *waProto.Message, isViewOnce bool) (vvMedia, bool) {
	inner := unwrapForwardable(msg)
	wrapped := inner != msg
	if img := inner.GetImageMessage(); img != nil && (wrapped || isViewOnce || img.GetViewOnce()) {
		return vvMedia{img: img}, true
	}
	if vid := inner.GetVideoMessage(); vid != nil && (wrapped || isViewOnce || vid.GetViewOnce()) {
		return vvMedia{vid: vid}, true
	}
	if aud := inner.GetAudioMessage(); aud != nil && (wrapped || isViewOnce || aud.GetViewOnce()) {
		return vvMedia{aud: aud}, true
	}
	return vvMedia{}, false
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

func detectLiveViewOnceMedia(msg *waProto.Message, isViewOnce bool) (vvMedia, bool) {
	inner := unwrapForwardable(msg)
	wrapped := isViewOnceWrapper(msg)
	if img := inner.GetImageMessage(); img != nil && (wrapped || isViewOnce || img.GetViewOnce()) {
		return vvMedia{img: img}, true
	}
	if vid := inner.GetVideoMessage(); vid != nil && (wrapped || isViewOnce || vid.GetViewOnce()) {
		return vvMedia{vid: vid}, true
	}
	if aud := inner.GetAudioMessage(); aud != nil && (wrapped || isViewOnce || aud.GetViewOnce()) {
		return vvMedia{aud: aud}, true
	}
	return vvMedia{}, false
}

func detectViewOnceFromEvent(evt *events.Message) (vvMedia, bool) {
	if media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce); ok {
		return media, true
	}
	if evt.RawMessage != nil && evt.RawMessage != evt.Message {
		if media, ok := detectLiveViewOnceMedia(evt.RawMessage, evt.IsViewOnce); ok {
			return media, true
		}
	}
	return vvMedia{}, false
}

func vvMediaKind(media vvMedia) string {
	switch {
	case media.img != nil:
		return "image"
	case media.vid != nil:
		return "video"
	case media.aud != nil:
		return "audio"
	default:
		return "none"
	}
}

func vvMediaHasDownloadInfo(media vvMedia) bool {
	switch {
	case media.img != nil:
		return media.img.GetDirectPath() != "" && len(media.img.GetMediaKey()) > 0
	case media.vid != nil:
		return media.vid.GetDirectPath() != "" && len(media.vid.GetMediaKey()) > 0
	case media.aud != nil:
		return media.aud.GetDirectPath() != "" && len(media.aud.GetMediaKey()) > 0
	default:
		return false
	}
}

func vvMediaHasMediaKey(media vvMedia) bool {
	switch {
	case media.img != nil:
		return len(media.img.GetMediaKey()) > 0
	case media.vid != nil:
		return len(media.vid.GetMediaKey()) > 0
	case media.aud != nil:
		return len(media.aud.GetMediaKey()) > 0
	default:
		return false
	}
}
