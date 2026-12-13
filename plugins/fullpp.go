package plugins

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"go.mau.fi/whatsmeow/types"
)

func fullPPConvert(data []byte) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "fullpp-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	inFile := filepath.Join(tmpDir, "input")
	outFile := filepath.Join(tmpDir, "output.jpg")
	if err := os.WriteFile(inFile, data, 0644); err != nil {
		return nil, err
	}
	cmd := exec.Command("convert", inFile, "-resize", "720x720", "-quality", "100", outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("convert: %w\n%s", err, string(out))
	}
	return os.ReadFile(outFile)
}

func setOwnProfilePicture(ctx *Context, jpeg []byte) error {
	_, err := ctx.Client.SetGroupPhoto(context.Background(), types.JID{}, jpeg)
	return err
}

func init() {
	Register(&Command{
		Pattern:  "fullpp",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *Context) error {
			quoted := QuotedMsg(ctx)
			if quoted == nil || quoted.GetImageMessage() == nil {
				ctx.Reply(T().FullppUsage)
				return nil
			}
			data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().FullppFailed, err.Error()))
				return nil
			}
			if jpeg, convErr := fullPPConvert(data); convErr == nil {
				data = jpeg
			}
			if err := setOwnProfilePicture(ctx, data); err != nil {
				ctx.Reply(fmt.Sprintf(T().FullppFailed, err.Error()))
				return nil
			}
			ctx.Reply(T().FullppUpdated)
			return nil
		},
	})
}
