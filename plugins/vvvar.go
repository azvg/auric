package plugins

import (
	"sync"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// VV is one simple variable that keeps every new view-once that
// arrives. The moment a view-once comes in, its full data is saved
// here first, and only then is it sent on. .vv and .rvv read from
// here too, so a view-once that was saved on arrival can still be
// opened later, even if the send failed.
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

// saveIncomingVV saves a newly arrived view-once into VV. Called for
// every incoming message; does nothing for normal messages.
func saveIncomingVV(evt *events.Message) {
	media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		return
	}
	saveVV(evt.Info.ID, evt.Message, media)
}
