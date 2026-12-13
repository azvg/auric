package search

import (
	"auric/plugins/core"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func init() {
	core.Register(&core.Command{Pattern: "news", Category: "search", Func: newsCmd})
}

type rssFeed struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	PubDate string `xml:"pubDate"`
	Source  string `xml:"source"`
}

func parseRSS(data []byte) ([]rssItem, error) {
	var feed rssFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	return feed.Channel.Items, nil
}

func formatNews(items []rssItem, limit int) string {
	if len(items) == 0 {
		return ""
	}
	if len(items) > limit {
		items = items[:limit]
	}
	var sb strings.Builder
	sb.WriteString(core.T().NewsHeader + "\n\n")
	for i, item := range items {
		fmt.Fprintf(&sb, "%d. %s\n%s\n", i+1, strings.TrimSpace(item.Title), strings.TrimSpace(item.Link))
		if i < len(items)-1 {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func newsCmd(ctx *core.Context) error {
	query := strings.TrimSpace(ctx.Text)
	feedURL := "https://news.google.com/rss?hl=en-US&gl=US&ceid=US:en"
	if query != "" {
		feedURL = "https://news.google.com/rss/search?q=" + url.QueryEscape(query) + "&hl=en-US&gl=US&ceid=US:en"
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(feedURL)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().NewsFailed, err.Error()))
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		ctx.Reply(fmt.Sprintf(core.T().NewsFailed, fmt.Sprintf("HTTP %d", resp.StatusCode)))
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().NewsFailed, err.Error()))
		return nil
	}
	items, err := parseRSS(body)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().NewsFailed, err.Error()))
		return nil
	}
	if len(items) == 0 {
		ctx.Reply(core.T().NewsEmpty)
		return nil
	}
	ctx.Reply(formatNews(items, 10))
	return nil
}
