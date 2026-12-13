package plugins

import (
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
	Register(&Command{Pattern: "circle", Category: "sticker", Func: circleCmd})
	Register(&Command{Pattern: "take", Category: "sticker", Func: takeCmd})
	Register(&Command{Pattern: "mp4", Category: "sticker", Func: mp4Cmd})
}

func circleCmd(ctx *Context) error {
	data, kind, _, err := downloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if kind != quotedMediaImage {
		ctx.Reply(T().CircleUsage)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-circle-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "circle.webp")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	filter := "scale=512:512:force_original_aspect_ratio=increase,crop=512:512,format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='if(lt(pow(X-256,2)+pow(Y-256,2),pow(254,2)),255,0)'"
	if err := ffmpegFilterFile(inFile, outFile, filter, "-c:v", "libwebp", "-lossless", "0", "-q:v", "90"); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if err := sendStickerBytes(ctx, applyStickerPackName(out), false); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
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

func takeCmd(ctx *Context) error {
	data, kind, _, err := downloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if kind != quotedMediaSticker {
		ctx.Reply(T().TakeUsage)
		return nil
	}
	pack, author := parseTakeArgs(ctx.Text)
	stickerData := data
	if pack != "" || author != "" {
		var err error
		stickerData, err = injectWebPExif(data, pack, author)
		if err != nil {
			ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
			return nil
		}
	}
	if err := sendStickerBytes(ctx, stickerData, quotedIsAnimatedSticker(ctx)); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
	}
	return nil
}

func mp4Cmd(ctx *Context) error {
	data, kind, _, err := downloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if kind != quotedMediaSticker || !quotedIsAnimatedSticker(ctx) {
		ctx.Reply(T().Mp4Usage)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-mp4-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "input.webp")
	outFile := filepath.Join(tmp, "output.mp4")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if err := runFFmpeg("-y", "-i", inFile, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-t", "15", outFile); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	out, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
		return nil
	}
	if err := sendVideoBytes(ctx, out, "video/mp4"); err != nil {
		ctx.Reply(fmt.Sprintf(T().MediaFailed, err.Error()))
	}
	return nil
}

func sendStickerBytes(ctx *Context, data []byte, animated bool) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	enqueueSend(sendTask{
		client: ctx.Client,
		to:     ctx.Event.Info.Chat,
		msg: &waProto.Message{StickerMessage: &waProto.StickerMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			Mimetype:      proto.String("image/webp"),
			IsAnimated:    proto.Bool(animated),
		}},
		id: ctx.Client.GenerateMessageID(),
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

	exifChunk := bytes.NewBuffer(nil)
	exifChunk.WriteString("EXIF")
	sizeBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(sizeBuf, uint32(len(exif)))
	exifChunk.Write(sizeBuf)
	exifChunk.Write(exif)
	if len(exif)%2 == 1 {
		exifChunk.WriteByte(0)
	}

	var out bytes.Buffer
	out.Write(webp[:12])
	out.Write(exifChunk.Bytes())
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
		if tag != "EXIF" {
			out.Write(webp[off:end])
		}
		off = end
	}
	result := out.Bytes()
	binary.LittleEndian.PutUint32(result[4:8], uint32(len(result)-8))
	return result, nil
}
