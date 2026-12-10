package plugins

import (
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
	Register(&Command{Pattern: "rmbg", Category: "media", Func: rmbgCmd})
}

func removeBgViaAPI(image []byte, filename, apiKey string) ([]byte, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("size", "auto")
	part, err := w.CreateFormFile("image_file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(image); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, "https://api.remove.bg/v1.0/removebg", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Api-Key", apiKey)
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		var apiErr struct {
			Errors []struct {
				Title string `json:"title"`
			} `json:"errors"`
		}
		if json.Unmarshal(data, &apiErr) == nil && len(apiErr.Errors) > 0 {
			return nil, fmt.Errorf("remove.bg: %s", apiErr.Errors[0].Title)
		}
		return nil, fmt.Errorf("remove.bg returned HTTP %d", resp.StatusCode)
	}
	return data, nil
}

func rmbgCmd(ctx *Context) error {
	apiKey := os.Getenv("REMOVE_BG_API_KEY")
	if apiKey == "" {
		ctx.Reply(T().RmbgNoKey)
		return nil
	}
	data, kind, mimetype, err := downloadQuotedMedia(ctx)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().RmbgFailed, err.Error()))
		return nil
	}
	if kind != quotedMediaImage {
		ctx.Reply(T().RmbgUsage)
		return nil
	}
	filename := "image" + extForMimetype(mimetype, ".jpg")
	out, err := removeBgViaAPI(data, filename, apiKey)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().RmbgFailed, err.Error()))
		return nil
	}
	if err := sendImageBytes(ctx, out, "image/png", ""); err != nil {
		ctx.Reply(fmt.Sprintf(T().RmbgFailed, err.Error()))
	}
	return nil
}
