package group

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func jpegConvert(data []byte) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "gpp-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	inFile := filepath.Join(tmpDir, "input")
	outFile := filepath.Join(tmpDir, "output.jpg")
	if err := os.WriteFile(inFile, data, 0644); err != nil {
		return nil, err
	}
	cmd := exec.Command("convert", inFile, "-resize", "640x640^", "-gravity", "center", "-extent", "640x640", "-quality", "90", outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("convert: %w\n%s", err, string(out))
	}
	return os.ReadFile(outFile)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "gpp",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func: func(ctx *core.Context) error {
			quoted := core.QuotedMsg(ctx)
			if quoted == nil || quoted.GetImageMessage() == nil {
				ctx.Reply(core.T().GppNoReply)
				return nil
			}
			data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().GppFailed, err.Error()))
				return nil
			}
			if _, err := ctx.Client.SetGroupPhoto(context.Background(), ctx.Event.Info.Chat, data); err != nil {
				converted, convErr := jpegConvert(data)
				if convErr != nil {
					ctx.Reply(fmt.Sprintf(core.T().GppFailed, err.Error()))
					return nil
				}
				if _, err := ctx.Client.SetGroupPhoto(context.Background(), ctx.Event.Info.Chat, converted); err != nil {
					ctx.Reply(fmt.Sprintf(core.T().GppFailed, err.Error()))
					return nil
				}
			}
			ctx.Reply(core.T().GppUpdated)
			return nil
		},
	})
}
