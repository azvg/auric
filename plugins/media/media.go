package media

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "mp3",
		Category: "media",
		Func:     mp3Cmd,
	})
	core.Register(&core.Command{
		Pattern:  "black",
		Category: "media",
		Func:     blackCmd,
	})
	core.Register(&core.Command{
		Pattern:  "trim",
		Category: "media",
		Func:     trimCmd,
	})
}

func mp3Cmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}

	var data []byte
	var err error
	if quoted.GetAudioMessage() != nil {
		data, err = ctx.Client.Download(context.Background(), quoted.GetAudioMessage())
	} else if quoted.GetVideoMessage() != nil {
		data, err = ctx.Client.Download(context.Background(), quoted.GetVideoMessage())
	} else {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	ctx.Reply(core.T().MediaProcessing)

	tmp, err := os.MkdirTemp("", "auric-mp3-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)

	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "output.mp3")

	if err = os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	if err = core.RunFFmpeg("-y", "-i", inFile, "-vn", "-ar", "44100", "-ac", "2", "-b:a", "192k", outFile); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	mp3Bytes, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	resp, err := ctx.Client.Upload(context.Background(), mp3Bytes, whatsmeow.MediaAudio)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	audioMsg := &waProto.AudioMessage{
		Mimetype:      proto.String("audio/mpeg"),
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
	}
	id := ctx.Client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    &waProto.Message{AudioMessage: audioMsg},
		ID:     id,
	})
	return nil
}

func blackCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil || quoted.GetAudioMessage() == nil {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}

	data, err := ctx.Client.Download(context.Background(), quoted.GetAudioMessage())
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	ctx.Reply(core.T().MediaProcessing)

	tmp, err := os.MkdirTemp("", "auric-black-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)

	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "output.mp4")

	if err = os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	if err = core.RunFFmpeg(
		"-y",
		"-f", "lavfi", "-i", "color=c=black:s=640x360:r=25",
		"-i", inFile,
		"-shortest",
		"-c:v", "libx264", "-c:a", "aac",
		outFile,
	); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	mp4Bytes, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	resp, err := ctx.Client.Upload(context.Background(), mp4Bytes, whatsmeow.MediaVideo)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	videoMsg := &waProto.VideoMessage{
		Mimetype:      proto.String("video/mp4"),
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
	}
	id := ctx.Client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    &waProto.Message{VideoMessage: videoMsg},
		ID:     id,
	})
	return nil
}

func trimCmd(ctx *core.Context) error {
	if len(ctx.Args) < 1 {
		ctx.Reply(core.T().TrimUsage)
		return nil
	}

	start := ctx.Args[0]
	end := ""
	if len(ctx.Args) >= 2 {
		end = ctx.Args[1]
	}

	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}

	isAudio := quoted.GetAudioMessage() != nil
	isVideo := quoted.GetVideoMessage() != nil
	if !isAudio && !isVideo {
		ctx.Reply(core.T().MediaNoReply)
		return nil
	}

	var data []byte
	var err error
	if isAudio {
		data, err = ctx.Client.Download(context.Background(), quoted.GetAudioMessage())
	} else {
		data, err = ctx.Client.Download(context.Background(), quoted.GetVideoMessage())
	}
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	ctx.Reply(core.T().MediaProcessing)

	ext := ".mp3"
	mediaType := whatsmeow.MediaAudio
	if isVideo {
		ext = ".mp4"
		mediaType = whatsmeow.MediaVideo
	}

	tmp, err := os.MkdirTemp("", "auric-trim-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)

	inFile := filepath.Join(tmp, "input")
	outFile := filepath.Join(tmp, "output"+ext)

	if err = os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	ffArgs := []string{"-y", "-ss", start}
	if end != "" {
		ffArgs = append(ffArgs, "-to", end)
	}
	ffArgs = append(ffArgs, "-i", inFile, "-c", "copy", outFile)

	if err = core.RunFFmpeg(ffArgs...); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	outBytes, err := os.ReadFile(outFile)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	uploadResp, err := ctx.Client.Upload(context.Background(), outBytes, mediaType)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().MediaFailed, err.Error()))
		return nil
	}

	id := ctx.Client.GenerateMessageID()
	var msg *waProto.Message

	if isAudio {
		mime := quoted.GetAudioMessage().GetMimetype()
		if mime == "" {
			mime = "audio/mpeg"
		}

		if strings.HasSuffix(ext, ".mp3") && strings.Contains(mime, "ogg") {
			outFile = strings.TrimSuffix(outFile, ".mp3") + ".ogg"
			mime = "audio/ogg; codecs=opus"
		}
		msg = &waProto.Message{
			AudioMessage: &waProto.AudioMessage{
				Mimetype:      proto.String(mime),
				URL:           proto.String(uploadResp.URL),
				DirectPath:    proto.String(uploadResp.DirectPath),
				MediaKey:      uploadResp.MediaKey,
				FileEncSHA256: uploadResp.FileEncSHA256,
				FileSHA256:    uploadResp.FileSHA256,
				FileLength:    proto.Uint64(uploadResp.FileLength),
			},
		}
	} else {
		mime := quoted.GetVideoMessage().GetMimetype()
		if mime == "" {
			mime = "video/mp4"
		}
		msg = &waProto.Message{
			VideoMessage: &waProto.VideoMessage{
				Mimetype:      proto.String(mime),
				URL:           proto.String(uploadResp.URL),
				DirectPath:    proto.String(uploadResp.DirectPath),
				MediaKey:      uploadResp.MediaKey,
				FileEncSHA256: uploadResp.FileEncSHA256,
				FileSHA256:    uploadResp.FileSHA256,
				FileLength:    proto.Uint64(uploadResp.FileLength),
			},
		}
	}

	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    msg,
		ID:     id,
	})
	return nil
}
