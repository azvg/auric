package media

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "compress",
		Category: "media",
		Func:     compressCmd,
	})
}

func compressCmd(ctx *core.Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		ctx.Reply(core.T().CompressUsage)
		return nil
	}
	quoted := ci.GetQuotedMessage()

	var data []byte
	var err error
	mimetype := "video/mp4"

	switch {
	case quoted.GetVideoMessage() != nil:
		vid := quoted.GetVideoMessage()
		data, err = ctx.Client.Download(context.Background(), vid)
		mimetype = vid.GetMimetype()
	case quoted.GetDocumentMessage() != nil && strings.HasPrefix(quoted.GetDocumentMessage().GetMimetype(), "video/"):
		doc := quoted.GetDocumentMessage()
		data, err = ctx.Client.Download(context.Background(), doc)
	default:
		ctx.Reply(core.T().CompressReplyVideo)
		return nil
	}

	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().CompressDownloadFailed, err.Error()))
		return nil
	}

	targetMB := int64(50)
	arg := strings.TrimSpace(ctx.Text)
	if arg != "" {
		if v, convErr := strconv.ParseInt(arg, 10, 64); convErr == nil && v > 0 {
			targetMB = v
		}
	}
	targetBytes := targetMB * 1024 * 1024

	ctx.Reply(fmt.Sprintf(core.T().CompressProgress, len(data)/1024/1024, targetMB))

	srcFile, err := os.CreateTemp("", "compress-src-*.mp4")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().CompressTempFailed, err.Error()))
		return nil
	}
	srcPath := srcFile.Name()
	defer os.Remove(srcPath)

	if _, werr := srcFile.Write(data); werr != nil {
		srcFile.Close()
		ctx.Reply(fmt.Sprintf(core.T().CompressTempWriteFail, werr.Error()))
		return nil
	}
	srcFile.Close()

	data = nil
	runtime.GC()

	compressedPath, err := compressVideoToFile(srcPath, targetBytes)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().CompressFailed, err.Error()))
		return nil
	}
	defer os.Remove(compressedPath)

	f, err := os.Open(compressedPath)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().CompressOpenFailed, err.Error()))
		return nil
	}
	defer f.Close()

	uploaded, err := ctx.Client.UploadReader(context.Background(), f, nil, whatsmeow.MediaVideo)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().CompressUploadFailed, err.Error()))
		return nil
	}

	id := ctx.Client.GenerateMessageID()
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{
			VideoMessage: &waProto.VideoMessage{
				URL:           proto.String(uploaded.URL),
				DirectPath:    proto.String(uploaded.DirectPath),
				MediaKey:      uploaded.MediaKey,
				FileEncSHA256: uploaded.FileEncSHA256,
				FileSHA256:    uploaded.FileSHA256,
				FileLength:    proto.Uint64(uploaded.FileLength),
				Mimetype:      proto.String(mimetype),
				JPEGThumbnail: core.DefaultThumbnail(),
			},
		},
		ID: id,
	})
	return nil
}

func probeDurationSeconds(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

func compressVideoToFile(srcPath string, targetBytes int64) (string, error) {
	dstPath := srcPath + "-out.mp4"

	durSec, err := probeDurationSeconds(srcPath)
	if err != nil || durSec <= 0 {
		durSec = 60
	}

	targetBitsTotal := float64(targetBytes) * 8 * 0.92
	videoBitrate := int64(targetBitsTotal / durSec)
	audioBitrate := int64(96000)
	videoBitrate -= audioBitrate
	if videoBitrate < 150000 {
		videoBitrate = 150000
	}

	cmd := exec.Command("ffmpeg", "-y",
		"-i", srcPath,
		"-c:v", "libx264",
		"-b:v", fmt.Sprintf("%d", videoBitrate),
		"-maxrate", fmt.Sprintf("%d", videoBitrate*2),
		"-bufsize", fmt.Sprintf("%d", videoBitrate*2),
		"-vf", "scale='min(854,iw)':-2",
		"-preset", "veryfast",
		"-c:a", "aac",
		"-b:a", fmt.Sprintf("%d", audioBitrate),
		"-movflags", "+faststart",
		dstPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s", string(out))
	}
	return dstPath, nil
}
