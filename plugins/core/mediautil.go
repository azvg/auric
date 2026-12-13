package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

type quotedMediaKind int

const (
	quotedMediaNone quotedMediaKind = iota
	QuotedMediaImage
	QuotedMediaVideo
	QuotedMediaAudio
	QuotedMediaSticker
	quotedMediaDocument
)

func DownloadQuotedMedia(ctx *Context) ([]byte, quotedMediaKind, string, error) {
	quoted := QuotedMsg(ctx)
	if quoted == nil {
		return nil, quotedMediaNone, "", nil
	}
	switch {
	case quoted.GetImageMessage() != nil:
		data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
		return data, QuotedMediaImage, quoted.GetImageMessage().GetMimetype(), err
	case quoted.GetVideoMessage() != nil:
		data, err := ctx.Client.Download(context.Background(), quoted.GetVideoMessage())
		return data, QuotedMediaVideo, quoted.GetVideoMessage().GetMimetype(), err
	case quoted.GetAudioMessage() != nil:
		data, err := ctx.Client.Download(context.Background(), quoted.GetAudioMessage())
		return data, QuotedMediaAudio, quoted.GetAudioMessage().GetMimetype(), err
	case quoted.GetStickerMessage() != nil:
		data, err := ctx.Client.Download(context.Background(), quoted.GetStickerMessage())
		return data, QuotedMediaSticker, quoted.GetStickerMessage().GetMimetype(), err
	case quoted.GetDocumentMessage() != nil:
		data, err := ctx.Client.Download(context.Background(), quoted.GetDocumentMessage())
		return data, quotedMediaDocument, quoted.GetDocumentMessage().GetMimetype(), err
	}
	return nil, quotedMediaNone, "", nil
}

func QuotedIsAnimatedSticker(ctx *Context) bool {
	quoted := QuotedMsg(ctx)
	if quoted == nil || quoted.GetStickerMessage() == nil {
		return false
	}
	return quoted.GetStickerMessage().GetIsAnimated()
}

func SendImageBytes(ctx *Context, data []byte, mimetype, caption string) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	if mimetype == "" {
		mimetype = "image/png"
	}
	msg := &waProto.ImageMessage{
		Mimetype:      proto.String(mimetype),
		URL:           proto.String(uploaded.URL),
		DirectPath:    proto.String(uploaded.DirectPath),
		MediaKey:      uploaded.MediaKey,
		FileEncSHA256: uploaded.FileEncSHA256,
		FileSHA256:    uploaded.FileSHA256,
		FileLength:    proto.Uint64(uploaded.FileLength),
	}
	if caption != "" {
		msg.Caption = proto.String(caption)
	}
	EnqueueSend(SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    &waProto.Message{ImageMessage: msg},
		ID:     ctx.Client.GenerateMessageID(),
	})
	return nil
}

func SendVideoBytes(ctx *Context, data []byte, mimetype string) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaVideo)
	if err != nil {
		return err
	}
	if mimetype == "" {
		mimetype = "video/mp4"
	}
	EnqueueSend(SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{VideoMessage: &waProto.VideoMessage{
			Mimetype:      proto.String(mimetype),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			JPEGThumbnail: DefaultThumbnail(),
		}},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func SendAudioBytes(ctx *Context, data []byte, mimetype string, ptt bool) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	if mimetype == "" {
		mimetype = "audio/mpeg"
	}
	EnqueueSend(SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{AudioMessage: &waProto.AudioMessage{
			Mimetype:      proto.String(mimetype),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			PTT:           proto.Bool(ptt),
		}},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func SendDocumentBytes(ctx *Context, data []byte, mimetype, filename string) error {
	uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaDocument)
	if err != nil {
		return err
	}
	if mimetype == "" {
		mimetype = "application/octet-stream"
	}
	if filename == "" {
		filename = "file"
	}
	EnqueueSend(SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{DocumentMessage: &waProto.DocumentMessage{
			Mimetype:      proto.String(mimetype),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			FileName:      proto.String(filename),
		}},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}

func FfmpegConvert(inFile, outFile string, args ...string) error {
	full := append([]string{"-y", "-i", inFile}, args...)
	full = append(full, outFile)
	return RunFFmpeg(full...)
}

func FfmpegFilterFile(inFile, outFile, filter string, extraArgs ...string) error {
	args := []string{"-y", "-i", inFile, "-vf", filter}
	args = append(args, extraArgs...)
	args = append(args, outFile)
	return RunFFmpeg(args...)
}

func FfmpegAudioFilterFile(inFile, outFile, filter string, extraArgs ...string) error {
	args := []string{"-y", "-i", inFile, "-af", filter}
	args = append(args, extraArgs...)
	args = append(args, outFile)
	return RunFFmpeg(args...)
}

func ProbeVideoDimensions(inFile string) (width, height int, fps float64, err error) {
	cmd := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,r_frame_rate", "-of", "csv=p=0:s=x", inFile)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, 0, fmt.Errorf("ffprobe: %w", err)
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "x")
	if len(parts) != 3 {
		return 0, 0, 0, fmt.Errorf("ffprobe: unexpected output %q", strings.TrimSpace(string(out)))
	}
	if _, err := fmt.Sscanf(parts[0], "%d", &width); err != nil {
		return 0, 0, 0, fmt.Errorf("ffprobe: bad width %q", parts[0])
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &height); err != nil {
		return 0, 0, 0, fmt.Errorf("ffprobe: bad height %q", parts[1])
	}
	var num, den int
	if _, err := fmt.Sscanf(parts[2], "%d/%d", &num, &den); err != nil {
		return 0, 0, 0, fmt.Errorf("ffprobe: bad frame rate %q", parts[2])
	}
	if den == 0 {
		fps = float64(num)
	} else {
		fps = float64(num) / float64(den)
	}
	if width%2 == 1 {
		width--
	}
	if height%2 == 1 {
		height--
	}
	return width, height, fps, nil
}

func HasAudioStream(inFile string) bool {
	cmd := exec.Command("ffprobe", "-v", "error", "-select_streams", "a",
		"-show_entries", "stream=index", "-of", "csv=p=0", inFile)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}

func ChatStateDir(base, chatJID string) string {
	safe := strings.NewReplacer("@", "_", ".", "_", ":", "_", "/", "_").Replace(chatJID)
	return filepath.Join(os.TempDir(), base, safe)
}

func ExtForMimetype(mimetype, fallback string) string {
	switch {
	case strings.Contains(mimetype, "jpeg") || strings.Contains(mimetype, "jpg"):
		return ".jpg"
	case strings.Contains(mimetype, "png"):
		return ".png"
	case strings.Contains(mimetype, "webp"):
		return ".webp"
	case strings.Contains(mimetype, "mp4"):
		return ".mp4"
	case strings.Contains(mimetype, "mpeg"):
		return ".mp3"
	case strings.Contains(mimetype, "ogg"):
		return ".ogg"
	case strings.Contains(mimetype, "pdf"):
		return ".pdf"
	}
	return fallback
}

func QuotedMsg(ctx *Context) *waProto.Message {
	return ctx.Event.Message.GetExtendedTextMessage().GetContextInfo().GetQuotedMessage()
}

func RunFFmpeg(args ...string) error {
	cmd := exec.Command("ffmpeg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w\n%s", err, string(out))
	}
	return nil
}

func UnwrapForwardable(msg *waProto.Message) *waProto.Message {
	if msg == nil {
		return nil
	}
	if m := msg.GetEphemeralMessage(); m != nil {
		return UnwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessage(); m != nil {
		return UnwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessageV2(); m != nil {
		return UnwrapForwardable(m.GetMessage())
	}
	if m := msg.GetViewOnceMessageV2Extension(); m != nil {
		return UnwrapForwardable(m.GetMessage())
	}
	if m := msg.GetDocumentWithCaptionMessage(); m != nil {
		return UnwrapForwardable(m.GetMessage())
	}
	return msg
}

func ParsePoll(text string) (string, []string, error) {
	parts := strings.Split(text, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) < 3 {
		return "", nil, errors.New("need a question and at least 2 options")
	}
	question := parts[0]
	var options []string
	for _, p := range parts[1:] {
		if p != "" {
			options = append(options, p)
		}
	}
	if question == "" {
		return "", nil, errors.New("poll question is empty")
	}
	if len(options) < 2 {
		return "", nil, errors.New("need at least 2 options")
	}
	if len(options) > 12 {
		return "", nil, errors.New("at most 12 options")
	}
	return question, options, nil
}
