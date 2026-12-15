package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "ocr",
		Category: "utility",
		Func:     ocrCmd,
	})
}

func ocrCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		quoted = ctx.Event.Message
	}
	quoted = core.UnwrapForwardable(quoted)
	var img *waProto.ImageMessage
	if quoted != nil {
		img = quoted.GetImageMessage()
	}
	if img == nil {
		ctx.Reply(core.T().OCRUsage)
		return nil
	}
	data, err := ctx.Client.Download(context.Background(), img)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().OCRFailed, err.Error()))
		return nil
	}
	if _, err := exec.LookPath("tesseract"); err != nil {
		ctx.Reply(core.T().OCRNoTesseract)
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-ocr-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().OCRFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "image.jpg")
	if err := os.WriteFile(inFile, data, 0600); err != nil {
		ctx.Reply(fmt.Sprintf(core.T().OCRFailed, err.Error()))
		return nil
	}
	out, err := exec.Command("tesseract", inFile, "stdout").Output()
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().OCRFailed, err.Error()))
		return nil
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		ctx.Reply(core.T().OCRNoText)
		return nil
	}
	ctx.Reply(text)
	return nil
}
