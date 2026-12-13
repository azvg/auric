package utility

import (
	"auric/plugins/core"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func translateEndpoint() string {
	if v := strings.TrimSpace(os.Getenv("TRANSLATE_API_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://translate.googleapis.com/translate_a/single"
}

func parseTranslateResponse(body []byte) (string, error) {
	var parsed []any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed) == 0 {
		return "", fmt.Errorf("empty response")
	}
	sentences, ok := parsed[0].([]any)
	if !ok {
		return "", fmt.Errorf("unexpected response")
	}
	var sb strings.Builder
	for _, s := range sentences {
		parts, ok := s.([]any)
		if !ok || len(parts) == 0 {
			continue
		}
		if text, ok := parts[0].(string); ok {
			sb.WriteString(text)
		}
	}
	return sb.String(), nil
}

func translateText(ctx context.Context, text, to, from string) (string, error) {
	params := url.Values{}
	params.Set("client", "gtx")
	params.Set("sl", from)
	params.Set("tl", to)
	params.Set("dt", "t")
	params.Set("q", text)
	if key := strings.TrimSpace(os.Getenv("TRANSLATE_API_KEY")); key != "" {
		params.Set("key", key)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		translateEndpoint()+"?"+params.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translate: %s", resp.Status)
	}
	return parseTranslateResponse(body)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "trt",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			quoted := core.QuotedMsg(ctx)
			text := ""
			if quoted != nil {
				text = strings.TrimSpace(quoted.GetConversation())
				if text == "" {
					text = strings.TrimSpace(quoted.GetExtendedTextMessage().GetText())
				}
			}
			if text == "" {
				ctx.Reply(core.T().TrtUsage)
				return nil
			}
			to := core.BotSettings.GetLanguage()
			from := "auto"
			if len(ctx.Args) >= 1 {
				to = strings.ToLower(ctx.Args[0])
			}
			if len(ctx.Args) >= 2 {
				from = strings.ToLower(ctx.Args[1])
			}
			out, err := translateText(context.Background(), text, to, from)
			if err != nil || strings.TrimSpace(out) == "" {
				if err == nil {
					err = fmt.Errorf("empty result")
				}
				ctx.Reply(fmt.Sprintf(core.T().TrtFailed, err.Error()))
				return nil
			}
			ctx.Reply(out)
			return nil
		},
	})
}
