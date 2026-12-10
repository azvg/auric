package plugins

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/makiuchi-d/gozxing"
	zxqrcode "github.com/makiuchi-d/gozxing/qrcode"
	goqrcode "github.com/skip2/go-qrcode"
)

func init() {
	Register(&Command{Pattern: "qr", Category: "misc", Func: qrCmd})
}

func qrCmd(ctx *Context) error {
	text := strings.TrimSpace(ctx.Text)
	if text != "" {
		png, err := goqrcode.Encode(text, goqrcode.Medium, 512)
		if err != nil {
			ctx.Reply(fmt.Sprintf(T().QrFailed, err.Error()))
			return nil
		}
		if err := sendImageBytes(ctx, png, "image/png", ""); err != nil {
			ctx.Reply(fmt.Sprintf(T().QrFailed, err.Error()))
		}
		return nil
	}
	data, kind, _, err := downloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().QrFailed, err.Error()))
		return nil
	}
	if kind != quotedMediaImage {
		ctx.Reply(T().QrUsage)
		return nil
	}
	result, err := decodeQR(data)
	if err != nil {
		ctx.Reply(T().QrNotFound)
		return nil
	}
	ctx.Reply(result)
	return nil
}

func decodeQR(data []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	reader := zxqrcode.NewQRCodeReader()
	result, err := reader.Decode(bitmap, nil)
	if err != nil {
		return "", err
	}
	return result.GetText(), nil
}
