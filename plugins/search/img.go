package search

import (
	"auric/plugins/core"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func init() {
	core.Register(&core.Command{Pattern: "img", Category: "search", Func: imgCmd})
}

var imgCountRe = regexp.MustCompile(`\d+`)

type openverseImage struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

type openverseResponse struct {
	Results []openverseImage `json:"results"`
}

func parseImgArgs(text string) (query string, limit int) {
	limit = 3
	if m := imgCountRe.FindString(text); m != "" {
		if n, err := strconv.Atoi(m); err == nil && n >= 1 && n <= 5 {
			limit = n
		}
		text = strings.Replace(text, m, "", 1)
	}
	return strings.TrimSpace(text), limit
}

func searchOpenverse(query string, limit int) ([]openverseImage, error) {
	apiURL := "https://api.openverse.org/v1/images/?q=" + url.QueryEscape(query) + "&page_size=" + strconv.Itoa(limit) + "&filter_dead=false"
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Auric/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openverse returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var result openverseResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result.Results, nil
}

func imgCmd(ctx *core.Context) error {
	query, limit := parseImgArgs(ctx.Text)
	if query == "" {
		ctx.Reply(core.T().ImgUsage)
		return nil
	}
	results, err := searchOpenverse(query, limit)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ImgNoResult, query))
		return nil
	}
	if len(results) == 0 {
		ctx.Reply(fmt.Sprintf(core.T().ImgNoResult, query))
		return nil
	}
	if len(results) > limit {
		results = results[:limit]
	}
	ctx.Reply(fmt.Sprintf(core.T().ImgDownloading, len(results), query))
	client := &http.Client{Timeout: 60 * time.Second}
	for _, img := range results {
		if img.URL == "" {
			continue
		}
		resp, err := client.Get(img.URL)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
		resp.Body.Close()
		if err != nil || len(data) == 0 {
			continue
		}
		mimetype := resp.Header.Get("Content-Type")
		if idx := strings.Index(mimetype, ";"); idx != -1 {
			mimetype = mimetype[:idx]
		}
		if !strings.HasPrefix(mimetype, "image/") {
			mimetype = "image/jpeg"
		}
		if err := core.SendImageBytes(ctx, data, mimetype, img.Title); err != nil {
			ctx.Reply(fmt.Sprintf(core.T().ImgSendFailed, err.Error()))
			return nil
		}
	}
	return nil
}
