package plugins

import (
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const vvMediaMaxAge = 24 * time.Hour
const vvMediaMaxRows = 500

func storeViewOnceMedia(evt *events.Message) {
	media, ok := detectLiveViewOnceMedia(evt.Message, evt.IsViewOnce)
	if !ok {
		return
	}
	var kind, directPath, mimetype, caption string
	var mediaKey, fileSHA256, fileEncSHA256, waveform []byte
	var fileLength uint64
	var ptt int
	var seconds uint32
	switch {
	case media.img != nil:
		kind = "image"
		m := media.img
		directPath, mediaKey, fileSHA256, fileEncSHA256 = m.GetDirectPath(), m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256()
		mimetype, fileLength, caption = m.GetMimetype(), m.GetFileLength(), m.GetCaption()
	case media.vid != nil:
		kind = "video"
		m := media.vid
		directPath, mediaKey, fileSHA256, fileEncSHA256 = m.GetDirectPath(), m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256()
		mimetype, fileLength, caption = m.GetMimetype(), m.GetFileLength(), m.GetCaption()
	case media.aud != nil:
		kind = "audio"
		m := media.aud
		directPath, mediaKey, fileSHA256, fileEncSHA256 = m.GetDirectPath(), m.GetMediaKey(), m.GetFileSHA256(), m.GetFileEncSHA256()
		mimetype, fileLength = m.GetMimetype(), m.GetFileLength()
		if m.GetPTT() {
			ptt = 1
		}
		seconds, waveform = m.GetSeconds(), m.GetWaveform()
	}
	if directPath == "" {
		return
	}
	now := time.Now().Unix()
	settingsDB.Exec(`DELETE FROM vv_media WHERE created_at < ?`, now-int64(vvMediaMaxAge/time.Second))
	settingsDB.Exec(`INSERT INTO vv_media (id, kind, direct_path, media_key, file_sha256, file_enc_sha256, mimetype, file_length, caption, ptt, seconds, waveform, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind, direct_path=excluded.direct_path, media_key=excluded.media_key, file_sha256=excluded.file_sha256, file_enc_sha256=excluded.file_enc_sha256, mimetype=excluded.mimetype, file_length=excluded.file_length, caption=excluded.caption, ptt=excluded.ptt, seconds=excluded.seconds, waveform=excluded.waveform, created_at=excluded.created_at`,
		evt.Info.ID, kind, directPath, mediaKey, fileSHA256, fileEncSHA256, mimetype, fileLength, caption, ptt, seconds, waveform, now)
	settingsDB.Exec(`DELETE FROM vv_media WHERE id NOT IN (SELECT id FROM vv_media ORDER BY created_at DESC LIMIT ?)`, vvMediaMaxRows)
}

func getStoredViewOnceMedia(id string) (vvMedia, bool) {
	var kind, directPath, mimetype, caption string
	var mediaKey, fileSHA256, fileEncSHA256, waveform []byte
	var fileLength uint64
	var ptt int
	var seconds uint32
	err := settingsDB.QueryRow(`SELECT kind, direct_path, media_key, file_sha256, file_enc_sha256, mimetype, file_length, caption, ptt, seconds, waveform FROM vv_media WHERE id = ?`, id).Scan(&kind, &directPath, &mediaKey, &fileSHA256, &fileEncSHA256, &mimetype, &fileLength, &caption, &ptt, &seconds, &waveform)
	if err != nil {
		return vvMedia{}, false
	}
	switch kind {
	case "image":
		return vvMedia{img: &waProto.ImageMessage{
			DirectPath:    proto.String(directPath),
			MediaKey:      mediaKey,
			FileSHA256:    fileSHA256,
			FileEncSHA256: fileEncSHA256,
			Mimetype:      proto.String(mimetype),
			FileLength:    proto.Uint64(fileLength),
			Caption:       proto.String(caption),
		}}, true
	case "video":
		return vvMedia{vid: &waProto.VideoMessage{
			DirectPath:    proto.String(directPath),
			MediaKey:      mediaKey,
			FileSHA256:    fileSHA256,
			FileEncSHA256: fileEncSHA256,
			Mimetype:      proto.String(mimetype),
			FileLength:    proto.Uint64(fileLength),
			Caption:       proto.String(caption),
		}}, true
	case "audio":
		return vvMedia{aud: &waProto.AudioMessage{
			DirectPath:    proto.String(directPath),
			MediaKey:      mediaKey,
			FileSHA256:    fileSHA256,
			FileEncSHA256: fileEncSHA256,
			Mimetype:      proto.String(mimetype),
			FileLength:    proto.Uint64(fileLength),
			PTT:           proto.Bool(ptt == 1),
			Seconds:       proto.Uint32(seconds),
			Waveform:      waveform,
		}}, true
	}
	return vvMedia{}, false
}
