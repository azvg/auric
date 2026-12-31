package download

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

const dlDocumentThreshold = 64 * 1024 * 1024

func init() {
	core.Register(&core.Command{
		Pattern:  "dl",
		Category: "download",
		Func:     dlCmd,
	})
}

func dlTarget(input string) (target string, ok bool) {
	target = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "mp3 "))
	if target == "" || strings.HasPrefix(target, "-") {
		return "", false
	}
	return target, true
}

func dlErrorLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines {
		if strings.Contains(line, "no such option") {
			return strings.TrimSpace(line)
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "ERROR:") {
			return strings.TrimSpace(line)
		}
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return strings.TrimSpace(lines[i])
		}
	}
	return ""
}

func fetchDlTitle(input, cookieFile string) string {
	target, ok := dlTarget(input)
	if !ok {
		return ""
	}
	args := []string{"--get-title", "--default-search", "ytsearch"}
	if cookieFile != "" {
		args = append(args, "--cookies", cookieFile)
	}
	args = append(args, "--", target)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", args...).Output()
	if err != nil {
		return ""
	}
	title := strings.TrimSpace(string(out))
	if idx := strings.Index(title, "\n"); idx != -1 {
		title = title[:idx]
	}
	return title
}

func dlCmd(ctx *core.Context) error {
	input := strings.TrimSpace(ctx.Text)
	if input == "" {
		ctx.Reply(core.T().DlUsage)
		return nil
	}

	target, ok := dlTarget(input)
	if !ok {
		ctx.Reply(core.T().DlUsage)
		return nil
	}

	cookieFile := core.DLCookieFile
	if cookieFile == "" {
		if _, err := os.Stat("cookies.txt"); err == nil {
			abs, _ := filepath.Abs("cookies.txt")
			cookieFile = abs
		}
	} else {
		abs, _ := filepath.Abs(cookieFile)
		cookieFile = abs
	}

	if title := fetchDlTitle(input, cookieFile); title != "" {
		ctx.Reply(fmt.Sprintf(core.T().DlDownloading, title))
	}

	tmpDir, err := os.MkdirTemp("", "dl-*")
	if err != nil {
		ctx.Reply(core.T().DlTempDirFailed)
		return nil
	}
	defer os.RemoveAll(tmpDir)

	outTemplate := filepath.Join(tmpDir, "%(title).50s.%(ext)s")

	var args []string
	isAudio := false
	isURL := strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://")

	baseFlags := []string{
		"--no-playlist",
		"--concurrent-fragments", "4",
		"--no-part",
		"--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
	}

	if strings.HasPrefix(input, "mp3 ") {
		isAudio = true
		args = append([]string{
			"-x", "--audio-format", "mp3", "--audio-quality", "0",
		}, baseFlags...)
		args = append(args, "-o", outTemplate, "--", target)

	} else if isURL {
		args = append([]string{
			"-f", "sd/18/bestvideo[height<=720][vcodec*=h264]+bestaudio[acodec*=aac]/bestvideo[height<=720]+bestaudio/bestvideo+bestaudio/best",
			"--merge-output-format", "mp4",
		}, baseFlags...)
		args = append(args, "-o", outTemplate, "--", target)

	} else {
		isAudio = true
		args = append([]string{
			"-f", "ba/best",
			"-x", "--audio-format", "mp3", "--audio-quality", "0",
			"--default-search", "ytsearch",
		}, baseFlags...)
		args = append(args, "-o", outTemplate, "--", target)
	}

	cmdCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, runErr := exec.CommandContext(cmdCtx, "yt-dlp", args...).CombinedOutput()
	if runErr != nil && cookieFile != "" {
		cookieArgs := append(args[:len(args)-2], append([]string{"--cookies", cookieFile}, args[len(args)-2:]...)...)
		out, runErr = exec.CommandContext(cmdCtx, "yt-dlp", cookieArgs...).CombinedOutput()
	}
	if runErr != nil && !isURL {
		firstOut := out
		fallback := append([]string{}, args[:len(args)-2]...)
		fallback = append(fallback, "--ignore-errors", "--max-downloads", "1", "--match-filter", "title !~= (?i)slowed|reverb|remix|karaoke", "--", "scsearch10:"+target)
		out, runErr = exec.CommandContext(cmdCtx, "yt-dlp", fallback...).CombinedOutput()
		if files, _ := filepath.Glob(filepath.Join(tmpDir, "*")); len(files) > 0 {
			runErr = nil
		} else {
			out = firstOut
		}
	}
	if runErr != nil {
		line := dlErrorLine(string(out))
		if line == "" {
			line = runErr.Error()
		}
		ctx.Reply(core.T().DlFailed + "\n> " + line)
		return nil
	}

	files, err := filepath.Glob(filepath.Join(tmpDir, "*"))
	if err != nil || len(files) == 0 {
		ctx.Reply(core.T().DlNoFile)
		return nil
	}
	sort.Strings(files)

	filePath := files[0]
	stat, err := os.Stat(filePath)
	if err != nil {
		ctx.Reply(core.T().DlStatFailed)
		return nil
	}
	fileSize := uint64(stat.Size())

	f, err := os.Open(filePath)
	if err != nil {
		ctx.Reply(core.T().DlOpenFailed)
		return nil
	}
	defer f.Close()

	msgID := ctx.Event.Info.ID
	senderJID := ctx.Event.Info.Sender.String()
	chatJID := ctx.Event.Info.Chat.String()

	contextInfo := &waProto.ContextInfo{
		StanzaID:      proto.String(msgID),
		Participant:   proto.String(senderJID),
		QuotedMessage: &waProto.Message{Conversation: proto.String("")},
		RemoteJID:     proto.String(chatJID),
	}

	id := ctx.Client.GenerateMessageID()
	asDocument := fileSize > dlDocumentThreshold

	switch {
	case asDocument:
		mediaType := whatsmeow.MediaDocument
		mimetype := "video/mp4"
		if isAudio {
			mimetype = "audio/mpeg"
		}
		uploaded, err := ctx.Client.UploadReader(context.Background(), f, nil, mediaType)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().DlDocUploadFailed, err.Error()))
			return nil
		}
		core.EnqueueSend(core.SendTask{
			Client: ctx.Client,
			To:     ctx.Event.Info.Chat,
			Msg: &waProto.Message{
				DocumentMessage: &waProto.DocumentMessage{
					URL:           proto.String(uploaded.URL),
					DirectPath:    proto.String(uploaded.DirectPath),
					MediaKey:      uploaded.MediaKey,
					FileEncSHA256: uploaded.FileEncSHA256,
					FileSHA256:    uploaded.FileSHA256,
					FileLength:    proto.Uint64(uploaded.FileLength),
					Mimetype:      proto.String(mimetype),
					FileName:      proto.String(filepath.Base(filePath)),
					ContextInfo:   contextInfo,
				},
			},
			ID: id,
		})

	case isAudio:
		uploaded, err := ctx.Client.UploadReader(context.Background(), f, nil, whatsmeow.MediaAudio)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().DlAudioUploadFailed, err.Error()))
			return nil
		}
		core.EnqueueSend(core.SendTask{
			Client: ctx.Client,
			To:     ctx.Event.Info.Chat,
			Msg: &waProto.Message{
				AudioMessage: &waProto.AudioMessage{
					URL:           proto.String(uploaded.URL),
					DirectPath:    proto.String(uploaded.DirectPath),
					MediaKey:      uploaded.MediaKey,
					FileEncSHA256: uploaded.FileEncSHA256,
					FileSHA256:    uploaded.FileSHA256,
					FileLength:    proto.Uint64(uploaded.FileLength),
					Mimetype:      proto.String("audio/mpeg"),
					ContextInfo:   contextInfo,
				},
			},
			ID: id,
		})

	default:
		uploaded, err := ctx.Client.UploadReader(context.Background(), f, nil, whatsmeow.MediaVideo)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().DlVideoUploadFailed, err.Error()))
			return nil
		}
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
					Mimetype:      proto.String("video/mp4"),
					JPEGThumbnail: core.DefaultThumbnail(),
					ContextInfo:   contextInfo,
				},
			},
			ID: id,
		})
	}

	return nil
}
