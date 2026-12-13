package sticker

import (
	"auric/plugins/core"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{Pattern: "circle", Category: "sticker", Func: circleCmd})
	core.Register(&core.Command{Pattern: "take", Category: "sticker", Func: takeCmd})
	core.Register(&core.Command{Pattern: "mp4", Category: "sticker", Func: mp4Cmd})
}

func circleCmd(ctx *core.Context) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaImage {
		ctx.Reply(core.T().CircleUsage)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-circle-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "circle.webp")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	filter := "scale=512:512:force_original_aspect_ratio=increase,crop=512:512,format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='if(lt(pow(X-256,2)+pow(Y-256,2),pow(254,2)),255,0)'"
	if err := core.FfmpegFilterFile(inFile, outFile, filter, "-c:v", "libwebp", "-lossless", "0", "-q:v", "90"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := sendStickerBytes(ctx, applyStickerPackName(out), false); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func parsePackAuthor(value, defPack, defAuthor string) (string, string) {
	pack, author := defPack, defAuthor
	parts := strings.Split(value, ",")
	if len(parts) >= 1 && strings.TrimSpace(parts[0]) != "" {
		pack = strings.TrimSpace(parts[0])
	}
	if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
		author = strings.TrimSpace(parts[1])
	}
	return pack, author
}

func stickerPackName() (string, string) {
	value := strings.TrimSpace(os.Getenv("STICKER_PACKNAME"))
	if value == "false" {
		return "", ""
	}
	return parsePackAuthor(value, "Auric", "Auric")
}

func parseTakeArgs(text string) (string, string) {
	defPack, defAuthor := stickerPackName()
	return parsePackAuthor(text, defPack, defAuthor)
}

func applyStickerPackName(webp []byte) []byte {
	pack, author := stickerPackName()
	if pack == "" && author == "" {
		return webp
	}
	out, err := injectWebPExif(webp, pack, author)
	if err != nil {
		return webp
	}
	return out
}

func takeCmd(ctx *core.Context) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaSticker {
		ctx.Reply(core.T().TakeUsage)
		return nil
	}
	pack, author := parseTakeArgs(ctx.Text)
	stickerData := data
	if pack != "" || author != "" {
		var err error
		stickerData, err = injectWebPExif(data, pack, author)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
			return nil
		}
	}
	if err := sendStickerBytes(ctx, stickerData, core.QuotedIsAnimatedSticker(ctx)); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func mp4Cmd(ctx *core.Context) error {
	data, kind, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if kind != core.QuotedMediaSticker || !core.QuotedIsAnimatedSticker(ctx) {
		ctx.Reply(core.T().Mp4Usage)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-mp4-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input.webp")
	outFile := filepath.Join(tmp, "output.mp4")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.RunFFmpeg("-y", "-i", inFile, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-t", "15", outFile); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	if err := core.SendVideoBytes(ctx, out, "video/mp4"); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
	}
	return nil
}

func sendStickerBytes(ctx *core.Context, data []byte, animated bool) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{StickerMessage: &waProto.StickerMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			Mimetype:      proto.String("image/webp"),
			IsAnimated:    proto.Bool(animated),
		}},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func injectWebPExif(webp []byte, pack, author string) ([]byte, error) {
	if len(webp) < 12 || string(webp[0:4]) != "RIFF" || string(webp[8:12]) != "WEBP" {
		return nil, fmt.Errorf("not a webp file")
	}
	meta := map[string]any{
		"sticker-pack-id":        "auric-sticker-pack",
		"sticker-pack-name":      pack,
		"sticker-pack-publisher": author,
		"emojis":                 []string{},
	}
	jsonBuf, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	header := []byte{73, 73, 42, 0, 8, 0, 0, 0, 1, 0, 65, 87, 7, 0, 0, 0, 0, 0, 22, 0, 0, 0}
	exif := append(append([]byte{}, header...), jsonBuf...)
	binary.LittleEndian.PutUint32(exif[14:18], uint32(len(jsonBuf)))

	type webpChunk struct {
		tag  string
		data []byte
	}
	var chunks []webpChunk
	hasVP8X := false
	width, height := 0, 0
	alpha := false
	off := 12
	for off+8 <= len(webp) {
		tag := string(webp[off : off+4])
		size := int(binary.LittleEndian.Uint32(webp[off+4 : off+8]))
		end := off + 8 + size
		if size%2 == 1 {
			end++
		}
		if end > len(webp) {
			break
		}
		payload := webp[off+8 : off+8+size]
		switch tag {
		case "VP8X":
			hasVP8X = true
		case "VP8 ":
			if len(payload) >= 10 && payload[3] == 0x9d && payload[4] == 0x01 && payload[5] == 0x2a {
				width = int(binary.LittleEndian.Uint16(payload[6:8]) & 0x3fff)
				height = int(binary.LittleEndian.Uint16(payload[8:10]) & 0x3fff)
			}
		case "VP8L":
			if len(payload) >= 5 && payload[0] == 0x2f {
				v := binary.LittleEndian.Uint32(payload[1:5])
				width = int(v&0x3fff) + 1
				height = int((v>>14)&0x3fff) + 1
				alpha = (v>>28)&1 == 1
			}
		case "ALPH":
			alpha = true
		}
		if tag != "EXIF" {
			chunks = append(chunks, webpChunk{tag, webp[off:end]})
		}
		off = end
	}

	var out bytes.Buffer
	out.Write(webp[:12])
	if !hasVP8X {
		if width == 0 || height == 0 {
			return nil, fmt.Errorf("cannot read webp dimensions")
		}
		flags := byte(0x08)
		if alpha {
			flags |= 0x10
		}
		vp8x := make([]byte, 18)
		copy(vp8x[0:4], "VP8X")
		binary.LittleEndian.PutUint32(vp8x[4:8], 10)
		vp8x[8] = flags
		w := width - 1
		h := height - 1
		vp8x[12] = byte(w)
		vp8x[13] = byte(w >> 8)
		vp8x[14] = byte(w >> 16)
		vp8x[15] = byte(h)
		vp8x[16] = byte(h >> 8)
		vp8x[17] = byte(h >> 16)
		out.Write(vp8x)
	}
	for _, c := range chunks {
		data := c.data
		if c.tag == "VP8X" && len(data) >= 9 {
			data = append([]byte{}, data...)
			data[8] |= 0x08
		}
		out.Write(data)
	}
	out.WriteString("EXIF")
	sizeBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(sizeBuf, uint32(len(exif)))
	out.Write(sizeBuf)
	out.Write(exif)
	if len(exif)%2 == 1 {
		out.WriteByte(0)
	}
	result := out.Bytes()
	binary.LittleEndian.PutUint32(result[4:8], uint32(len(result)-8))
	return result, nil
}
