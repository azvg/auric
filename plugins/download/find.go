package download

import (
	"auric/plugins/core"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"time"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "find",
		Category: "download",
		Func:     findCmd,
	})
}

func findCmd(ctx *core.Context) error {
	data, _, _, err := core.DownloadQuotedMedia(ctx)
	if err != nil || len(data) == 0 {
		ctx.Reply(core.T().FindUsage)
		return nil
	}
	token := os.Getenv("AUDD_TOKEN")
	if token == "" {
		token = "test"
	}
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("api_token", token)
	_ = writer.WriteField("return", "apple_music,spotify")
	part, _ := writer.CreateFormFile("file", "audio.mp3")
	_, _ = part.Write(data)
	_ = writer.Close()
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Post("https://api.audd.io/", writer.FormDataContentType(), body)
	if err != nil {
		ctx.Reply(core.T().FindFailed)
		return nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var result struct {
		Status string `json:"status"`
		Result *struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
			Album  string `json:"album"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Result == nil {
		ctx.Reply(core.T().FindFailed)
		return nil
	}
	ctx.Reply(fmt.Sprintf(core.T().FindResult, result.Result.Title, result.Result.Artist, result.Result.Album))
	return nil
}
