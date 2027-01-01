package download

import (
	"auric/plugins/core"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var socialSites = map[string][]string{
	"tiktok":  {"tiktok.com"},
	"insta":   {"instagram.com"},
	"fb":      {"facebook.com", "fb.watch"},
	"snap":    {"snapchat.com"},
	"reddit":  {"reddit.com", "redd.it"},
	"spotify": {"spotify.com"},
}

func init() {
	for name := range socialSites {
		if name == "tiktok" {
			continue
		}
		site := name
		core.Register(&core.Command{
			Pattern:  site,
			Category: "download",
			Func: func(ctx *core.Context) error {
				return socialCmd(ctx, site)
			},
		})
	}
}

func socialCmd(ctx *core.Context, site string) error {
	link := strings.TrimSpace(ctx.Text)
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !validSocialHost(site, u.Hostname()) {
		ctx.Reply(fmt.Sprintf(core.T().SocialUsage, site))
		return nil
	}
	if site == "spotify" {
		title := spotifyTitle(link)
		if title == "" {
			ctx.Reply(core.T().DlFailed)
			return nil
		}
		ctx.Text = title
		return dlCmd(ctx)
	}
	ctx.Text = link
	return dlCmd(ctx)
}

func validSocialHost(site, host string) bool {
	host = strings.ToLower(host)
	for _, domain := range socialSites[site] {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func spotifyTitle(link string) string {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://open.spotify.com/oembed?url=" + url.QueryEscape(link))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var data struct {
		Title string `json:"title"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil {
		return ""
	}
	return strings.TrimSpace(data.Title)
}
