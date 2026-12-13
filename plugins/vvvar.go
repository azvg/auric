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
