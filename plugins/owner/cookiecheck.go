package owner

import (
	"archive/zip"
	"auric/plugins/core"
	"bytes"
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

type cookieSet struct {
	name   string
	header string
}

func parseCookies(data []byte) string {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, "[") {
		var items []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		if json.Unmarshal(data, &items) == nil && len(items) > 0 {
			var parts []string
			for _, item := range items {
				if item.Name != "" {
					parts = append(parts, item.Name+"="+item.Value)
				}
			}
			return strings.Join(parts, "; ")
		}
	}
	var parts []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#HttpOnly_") {
			continue
		}
		line = strings.TrimPrefix(line, "#HttpOnly_")
		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			fields = strings.Fields(line)
		}
		if len(fields) >= 7 {
			if expiry, err := strconv.ParseInt(fields[4], 10, 64); err == nil && expiry > 0 && expiry < time.Now().Unix() {
				continue
			}
			parts = append(parts, fields[5]+"="+strings.Join(fields[6:], " "))
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "; ")
	}
	if strings.Contains(text, "=") && !strings.Contains(text, "\n") {
		return text
	}
	return ""
}

func cookieSets(data []byte) []cookieSet {
	if reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		var sets []cookieSet
		for _, file := range reader.File {
			if file.FileInfo().IsDir() || file.UncompressedSize64 > 2<<20 {
				continue
			}
			rc, err := file.Open()
			if err != nil {
				continue
			}
			content, err := io.ReadAll(io.LimitReader(rc, 2<<20))
			rc.Close()
			if err != nil {
				continue
			}
			if header := parseCookies(content); header != "" {
				sets = append(sets, cookieSet{name: file.Name, header: header})
			}
			if len(sets) >= 100 {
				break
			}
		}
		return sets
	}
	if header := parseCookies(data); header != "" {
		return []cookieSet{{name: "cookie.txt", header: header}}
	}
	return nil
}

type cookieResponse struct {
	status int
	final  string
	body   string
}

func fetchCookie(target, header string) (cookieResponse, bool) {
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return cookieResponse{}, false
	}
	if header != "" {
		req.Header.Set("Cookie", header)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return cookieResponse{}, false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return cookieResponse{status: resp.StatusCode, final: resp.Request.URL.String(), body: string(body)}, true
}

func checkCookie(target, header string, baseline cookieResponse) bool {
	resp, ok := fetchCookie(target, header)
	if !ok || resp.status >= 400 {
		return false
	}
	final := strings.ToLower(resp.final)
	if strings.Contains(final, "/login") || strings.Contains(final, "/signin") || strings.Contains(final, "accounts.google.com") {
		return false
	}
	body := strings.ToLower(resp.body)
	baseBody := strings.ToLower(baseline.body)
	signIn := []string{"sign in", "sign-in", "log in", "login"}
	loggedIn := []string{"sign out", "log out", "logout", "my account", "account settings"}
	has := func(text string, words []string) bool {
		for _, word := range words {
			if strings.Contains(text, word) {
				return true
			}
		}
		return false
	}
	if has(body, loggedIn) && !has(baseBody, loggedIn) {
		return true
	}
	if has(baseBody, signIn) && has(body, signIn) {
		return false
	}
	if resp.final == baseline.final {
		return false
	}
	return true
}

func checkAppleCookie(header string) (bool, string) {
	token := ""
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "media-user-token=") {
			token = strings.TrimPrefix(part, "media-user-token=")
		}
	}
	if token == "" {
		return false, "no-token"
	}
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://uts-api.itunes.apple.com/uts/v2/favorites?sf=143441&locale=en-US&pfm=web&v=58&utsk=0&caller=web", nil)
	if err != nil {
		return false, "error"
	}
	req.Header.Set("Cookie", header)
	req.Header.Set("media-user-token", token)
	req.Header.Set("Origin", "https://tv.apple.com")
	req.Header.Set("Referer", "https://tv.apple.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return false, "error"
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	status := resp.StatusCode
	if status == 200 {
		return true, "200"
	}
	if checkAppleMusic(token) {
		return true, "music-200"
	}
	return false, fmt.Sprintf("%d", status)
}

var appleJWT = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

func checkAppleMusic(token string) bool {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://music.apple.com")
	if err != nil {
		return false
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	jwt := appleJWT.FindString(string(body))
	if jwt == "" {
		return false
	}
	req, err := http.NewRequest(http.MethodGet, "https://amp-api.music.apple.com/v1/me/storefront", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("media-user-token", token)
	req.Header.Set("Origin", "https://music.apple.com")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36")
	resp, err = client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == 200
}

func checkSurfsharkCookie(header string) (bool, string) {
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.surfshark.com/v1/account/users/me", nil)
	if err != nil {
		return false, "error"
	}
	req.Header.Set("Cookie", header)
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if i := strings.Index(part, "="); i > 0 {
			if value := part[i+1:]; strings.Count(value, ".") == 2 && strings.HasPrefix(value, "eyJ") {
				req.Header.Set("Authorization", "Bearer "+value)
			}
		}
	}
	req.Header.Set("Origin", "https://my.surfshark.com")
	req.Header.Set("Referer", "https://my.surfshark.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return false, "error"
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == 200, fmt.Sprintf("%d", resp.StatusCode)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "cookiecheck",
		IsOwner:  true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			target := strings.TrimSpace(ctx.Text)
			parsed, err := url.Parse(target)
			if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
				ctx.Reply(core.T().CookieUsage)
				return nil
			}
			data, _, _, err := core.DownloadQuotedMedia(ctx)
			if err != nil || len(data) == 0 {
				ctx.Reply(core.T().CookieUsage)
				return nil
			}
			sets := cookieSets(data)
			if len(sets) == 0 {
				ctx.Reply(core.T().CookieNone)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CookieChecking, len(sets)))
			baseline, _ := fetchCookie(target, "")
			var working []string
			reasons := map[string]int{}
			for _, set := range sets {
				workingCookie := checkCookie(target, set.header, baseline)
				if strings.Contains(parsed.Host, "apple.com") {
					var reason string
					workingCookie, reason = checkAppleCookie(set.header)
					reasons[reason]++
				}
				if strings.Contains(parsed.Host, "surfshark.com") {
					var reason string
					workingCookie, reason = checkSurfsharkCookie(set.header)
					reasons[reason]++
				}
				if workingCookie {
					working = append(working, set.name)
				}
			}
			debug := ""
			for reason, count := range reasons {
				debug += fmt.Sprintf("\n%s: %d", reason, count)
			}
			if len(working) == 0 {
				ctx.Reply(fmt.Sprintf(core.T().CookieResult, 0, len(sets)) + debug)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CookieResult, len(working), len(sets)) + debug + "\n\n" + strings.Join(working, "\n"))
			return nil
		},
	})
}
