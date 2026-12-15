package sticker

import (
	"auric/plugins/core"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{Pattern: "brat", Category: "sticker", Func: bratCmd})
}

func bratFace(size float64) (font.Face, error) {
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

func bratLines(face font.Face, text string, maxWidth int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		test := word
		if line != "" {
			test = line + " " + word
		}
		if font.MeasureString(face, test).Ceil() > maxWidth && line != "" {
			lines = append(lines, line)
			line = word
		} else {
			line = test
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func renderBrat(text string) ([]byte, error) {
	const size = 512
	const padding = 40
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, color.White)
		}
	}
	var face font.Face
	var lines []string
	fontSize := 120.0
	for fontSize > 20 {
		f, err := bratFace(fontSize)
		if err != nil {
			return nil, err
		}
		lines = bratLines(f, text, size-padding*2)
		if float64(len(lines))*(fontSize*1.15) <= size-padding*2 {
			face = f
			break
		}
		fontSize -= 6
	}
	if face == nil {
		f, err := bratFace(20)
		if err != nil {
			return nil, err
		}
		face = f
		fontSize = 20
		lines = bratLines(face, text, size-padding*2)
	}
	drawer := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.Black),
		Face: face,
	}
	y := padding + int(fontSize)
	for _, line := range lines {
		drawer.Dot = fixed.P(padding, y)
		drawer.DrawString(line)
		y += int(fontSize * 1.15)
	}
	tmpDir, err := os.MkdirTemp("", "brat-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	pngFile := filepath.Join(tmpDir, "brat.png")
	file, err := os.Create(pngFile)
	if err != nil {
		return nil, err
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		return nil, err
	}
	file.Close()
	webpFile := filepath.Join(tmpDir, "brat.webp")
	if err := core.RunFFmpeg("-i", pngFile, "-vcodec", "libwebp", "-lossless", "1", webpFile); err != nil {
		return nil, err
	}
	return os.ReadFile(webpFile)
}

func bratCmd(ctx *core.Context) error {
	text := strings.TrimSpace(ctx.Text)
	if text == "" {
		ctx.Reply(core.T().BratUsage)
		return nil
	}
	webpData, err := renderBrat(text)
	if err != nil {
		ctx.Reply(core.T().BratFailed)
		return nil
	}
	webpData = applyStickerPackName(webpData)
	uploaded, err := ctx.Client.Upload(context.Background(), webpData, whatsmeow.MediaImage)
	if err != nil {
		ctx.Reply(core.T().BratFailed)
		return nil
	}
	msg := &waProto.Message{
		StickerMessage: &waProto.StickerMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String("image/webp"),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(webpData))),
		},
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    msg,
		ID:     ctx.Client.GenerateMessageID(),
	})
	return nil
}
