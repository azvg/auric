package owner

import (
	"auric/plugins/core"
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
	cmd := exec.Command("ffmpeg", "-y", "-i", inFile, "-vf", "scale=720:720:force_original_aspect_ratio=decrease,pad=720:720:(ow-iw)/2:(oh-ih)/2", "-q:v", "2", outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %w\n%s", err, string(out))
	}
	return os.ReadFile(outFile)
}

func setOwnProfilePicture(ctx *core.Context, jpeg []byte) error {
	_, err := ctx.Client.SetGroupPhoto(context.Background(), types.JID{}, jpeg)
	return err
}

func init() {
	core.Register(&core.Command{
		Pattern:  "fullpp",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			quoted := core.QuotedMsg(ctx)
			if quoted == nil || quoted.GetImageMessage() == nil {
				ctx.Reply(core.T().FullppUsage)
				return nil
			}
			data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().FullppFailed, err.Error()))
				return nil
			}
			if jpeg, convErr := fullPPConvert(data); convErr == nil {
				data = jpeg
			}
			if err := setOwnProfilePicture(ctx, data); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().FullppFailed, err.Error()))
				return nil
			}
			ctx.Reply(core.T().FullppUpdated)
			return nil
		},
	})
}
