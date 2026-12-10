package plugins

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func init() {
	Register(&Command{Pattern: "ss", Category: "download", Func: ssCmd})
	Register(&Command{Pattern: "fullss", Category: "download", Func: fullssCmd})
}

var headlessBrowsers = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "firefox"}

func findHeadlessBrowser() string {
	for _, name := range headlessBrowsers {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func normalizeScreenshotURL(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if !strings.HasPrefix(input, "http://") && !strings.HasPrefix(input, "https://") {
		input = "https://" + input
	}
	if _, err := url.ParseRequestURI(input); err != nil {
		return ""
	}
	return input
}

func screenshotViaBrowser(target string, full bool) ([]byte, error) {
	browser := findHeadlessBrowser()
	if browser == "" {
		return nil, fmt.Errorf("no headless browser installed")
	}
	tmp, err := os.MkdirTemp("", "auric-ss-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	outFile := filepath.Join(tmp, "screenshot.png")
	var args []string
	if strings.Contains(filepath.Base(browser), "firefox") {
		args = []string{"--headless", "--screenshot", outFile}
		if full {
			args = append(args, "--window-size", "1280,8000")
		} else {
			args = append(args, "--window-size", "1280,900")
		}
		args = append(args, target)
	} else {
		args = []string{"--headless=new", "--disable-gpu", "--no-sandbox", "--hide-scrollbars", "--screenshot=" + outFile}
		if full {
			args = append(args, "--window-size=1280,8000")
		} else {
			args = append(args, "--window-size=1280,900")
		}
		args = append(args, target)
	}
	cmdCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, browser, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("browser screenshot failed: %w\n%s", err, string(out))
	}
	return os.ReadFile(outFile)
}

func screenshotViaAPI(target string, full bool) ([]byte, error) {
	apiURL := os.Getenv("SCREENSHOT_API_URL")
	if apiURL == "" {
		return nil, fmt.Errorf("SCREENSHOT_API_URL is not set")
	}
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("url", target)
	if full {
		q.Set("full", "1")
	} else {
		q.Set("full", "0")
	}
	if key := os.Getenv("SCREENSHOT_API_KEY"); key != "" {
		q.Set("key", key)
	}
	u.RawQuery = q.Encode()
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Get(u.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("screenshot API returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return nil, err
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "image/") {
		return nil, fmt.Errorf("screenshot API did not return an image (Content-Type: %s)", ct)
	}
	return data, nil
}

func screenshotCmd(ctx *Context, full bool) error {
	input := strings.TrimSpace(ctx.Text)
	if input == "" {
		if quoted := quotedMsg(ctx); quoted != nil {
			input = strings.TrimSpace(quoted.GetExtendedTextMessage().GetText())
			if input == "" {
				input = strings.TrimSpace(quoted.GetConversation())
			}
		}
	}
	target := normalizeScreenshotURL(input)
	if target == "" {
		ctx.Reply(T().SsUsage)
		return nil
	}
	if findHeadlessBrowser() != "" {
		img, err := screenshotViaBrowser(target, full)
		if err != nil {
			ctx.Reply(fmt.Sprintf(T().SsFailed, err.Error()))
			return nil
		}
		if err := sendImageBytes(ctx, img, "image/png", ""); err != nil {
			ctx.Reply(fmt.Sprintf(T().SsFailed, err.Error()))
		}
		return nil
	}
	if os.Getenv("SCREENSHOT_API_URL") == "" {
		ctx.Reply(T().SsUnavailable)
		return nil
	}
	img, err := screenshotViaAPI(target, full)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().SsFailed, err.Error()))
		return nil
	}
	if err := sendImageBytes(ctx, img, "image/png", ""); err != nil {
		ctx.Reply(fmt.Sprintf(T().SsFailed, err.Error()))
	}
	return nil
}

func ssCmd(ctx *Context) error {
	return screenshotCmd(ctx, false)
}

func fullssCmd(ctx *Context) error {
	return screenshotCmd(ctx, true)
}
