package sticker

import (
	"auric/plugins/core"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

const astickerSeconds = 15

var (
	savedAudioMu sync.Mutex
	savedAudio   = map[string]*waProto.AudioMessage{}
)

func init() {
	core.Register(&core.Command{
		Pattern:  "asticker",
		Category: "sticker",
		Func:     astickerCmd,
	})
}

func astickerFail(ctx *core.Context, err error) {
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	ctx.Reply(fmt.Sprintf(core.T().AstickerFailed, strings.TrimSpace(lines[len(lines)-1])))
}

func uploadOpusAudio(ctx *core.Context, inFile string, seconds int) (*waProto.AudioMessage, error) {
	outFile := inFile + ".ogg"
	var lastErr error
	for _, encoder := range []string{"libopus", "opus"} {
		args := []string{"-y", "-i", inFile, "-vn", "-map_metadata", "-1",
			"-c:a", encoder, "-ac", "1", "-ar", "48000", "-b:a", "64k"}
		if encoder == "opus" {
			args = append(args, "-strict", "experimental")
		}
		if seconds > 0 {
			args = append(args, "-t", fmt.Sprint(seconds))
		}
		args = append(args, "-f", "ogg", outFile)
		if err := core.RunFFmpeg(args...); err != nil {
			lastErr = err
			continue
		}
		data, err := os.ReadFile(outFile)
		if err != nil {
			return nil, err
		}
		uploaded, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
		if err != nil {
			return nil, err
		}
		return &waProto.AudioMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			Mimetype:      proto.String("audio/ogg; codecs=opus"),
			PTT:           proto.Bool(true),
		}, nil
	}
	return nil, lastErr
}

func setStickerAudio(sticker *waProto.StickerMessage, audio *waProto.AudioMessage) error {
	audioBytes, err := proto.Marshal(audio)
	if err != nil {
		return err
	}
	var buf [binary.MaxVarintLen64]byte
	var unknown []byte
	n := binary.PutUvarint(buf[:], 26<<3|2)
	unknown = append(unknown, buf[:n]...)
	n = binary.PutUvarint(buf[:], uint64(len(audioBytes)))
	unknown = append(unknown, buf[:n]...)
	unknown = append(unknown, audioBytes...)
	sticker.ProtoReflect().SetUnknown(unknown)
	return nil
}

func sendAudioSticker(ctx *core.Context, sticker *waProto.StickerMessage) {
	secret := make([]byte, 32)
	rand.Read(secret)
	msg := &waProto.Message{
		MessageContextInfo: &waProto.MessageContextInfo{MessageSecret: secret},
		AudioStickerMessage: &waProto.FutureProofMessage{
			Message: &waProto.Message{StickerMessage: sticker},
		},
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    msg,
		ID:     ctx.Client.GenerateMessageID(),
	})
}

func astickerCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(core.T().AstickerUsage)
		return nil
	}
	sender := core.SenderKey(ctx.Event)

	if quoted.GetStickerMessage() != nil {
		savedAudioMu.Lock()
		audio := savedAudio[sender]
		savedAudioMu.Unlock()
		if audio == nil {
			ctx.Reply(core.T().AstickerNoAudio)
			return nil
		}
		sticker := proto.Clone(quoted.GetStickerMessage()).(*waProto.StickerMessage)
		sticker.ContextInfo = nil
		if err := setStickerAudio(sticker, audio); err != nil {
			astickerFail(ctx, err)
			return nil
		}
		sendAudioSticker(ctx, sticker)
		return nil
	}

	if quoted.GetAudioMessage() != nil {
		audio := quoted.GetAudioMessage()
		if audio.GetPTT() {
			saved := proto.Clone(audio).(*waProto.AudioMessage)
			saved.ContextInfo = nil
			savedAudioMu.Lock()
			savedAudio[sender] = saved
			savedAudioMu.Unlock()
			ctx.Reply(core.T().AstickerSaved)
			return nil
		}
		data, err := ctx.Client.Download(context.Background(), audio)
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		tmpDir, _ := os.MkdirTemp("", "asticker-*")
		defer os.RemoveAll(tmpDir)
		inFile := filepath.Join(tmpDir, "input")
		if err := os.WriteFile(inFile, data, 0644); err != nil {
			astickerFail(ctx, err)
			return nil
		}
		saved, err := uploadOpusAudio(ctx, inFile, 0)
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		savedAudioMu.Lock()
		savedAudio[sender] = saved
		savedAudioMu.Unlock()
		ctx.Reply(core.T().AstickerSaved)
		return nil
	}

	if quoted.GetVideoMessage() != nil {
		data, err := ctx.Client.Download(context.Background(), quoted.GetVideoMessage())
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		tmpDir, _ := os.MkdirTemp("", "asticker-*")
		defer os.RemoveAll(tmpDir)
		inFile := filepath.Join(tmpDir, "input")
		if err := os.WriteFile(inFile, data, 0644); err != nil {
			astickerFail(ctx, err)
			return nil
		}
		probe, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a",
			"-show_entries", "stream=codec_type", "-of", "csv=p=0", inFile).Output()
		if err != nil || !strings.Contains(string(probe), "audio") {
			ctx.Reply(core.T().AstickerNoVideoAudio)
			return nil
		}
		audio, err := uploadOpusAudio(ctx, inFile, astickerSeconds)
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		outFile := filepath.Join(tmpDir, "output.webp")
		if err := core.RunFFmpeg("-y", "-i", inFile,
			"-t", fmt.Sprint(astickerSeconds),
			"-vf", "scale=512:512:force_original_aspect_ratio=decrease,fps=15",
			"-vcodec", "libwebp",
			"-lossless", "0",
			"-compression_level", "6",
			"-quality", "80",
			"-loop", "0",
			"-preset", "default",
			"-an",
			outFile,
		); err != nil {
			astickerFail(ctx, err)
			return nil
		}
		webpData, err := os.ReadFile(outFile)
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		webpData = applyStickerPackName(webpData)
		uploaded, err := ctx.Client.Upload(context.Background(), webpData, whatsmeow.MediaImage)
		if err != nil {
			astickerFail(ctx, err)
			return nil
		}
		sticker := &waProto.StickerMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(webpData))),
			Mimetype:      proto.String("image/webp"),
			IsAnimated:    proto.Bool(true),
		}
		if err := setStickerAudio(sticker, audio); err != nil {
			astickerFail(ctx, err)
			return nil
		}
		sendAudioSticker(ctx, sticker)
		return nil
	}

	ctx.Reply(core.T().AstickerUsage)
	return nil
}
