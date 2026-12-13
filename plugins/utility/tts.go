package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ttsLangRe = regexp.MustCompile(`\{([a-z]{2}(?:-[A-Z]{2})?)\}`)

func splitTTSChunks(text string, maxLen int) []string {
	words := strings.Fields(text)
	var chunks []string
	var cur strings.Builder
	for _, w := range words {
		if cur.Len() > 0 && cur.Len()+1+len(w) > maxLen {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		cur.WriteString(w)
		if cur.Len() > maxLen {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	return chunks
}

func fetchGoogleTTS(ctx context.Context, lang, text string) ([]byte, error) {
	var audio []byte
	client := &http.Client{Timeout: 30 * time.Second}
	for _, chunk := range splitTTSChunks(text, 200) {
		params := url.Values{}
		params.Set("ie", "UTF-8")
		params.Set("q", chunk)
		params.Set("tl", lang)
		params.Set("total", "1")
		params.Set("idx", "0")
		params.Set("textlen", fmt.Sprint(len(chunk)))
		params.Set("client", "tw-ob")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			"https://translate.google.com/translate_tts?"+params.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("google tts: %s", resp.Status)
		}
		audio = append(audio, data...)
	}
	return audio, nil
}

func sendTTSAudio(ctx *core.Context, mp3 []byte) error {
	tmpDir, err := os.MkdirTemp("", "auric-tts-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	mp3Path := filepath.Join(tmpDir, "tts.mp3")
	if err := os.WriteFile(mp3Path, mp3, 0600); err != nil {
		return err
	}
	opusPath := filepath.Join(tmpDir, "tts.opus")
	if err := core.RunFFmpeg("-y", "-i", mp3Path, "-vn", "-acodec", "libopus", opusPath); err != nil {
		return core.SendAudioBytes(ctx, mp3, "audio/mpeg", false)
	}
	opus, err := os.ReadFile(opusPath)
	if err != nil {
		return err
	}
	return core.SendAudioBytes(ctx, opus, "audio/ogg; codecs=opus", true)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "tts",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			text := strings.TrimSpace(ctx.Text)
			if text == "" {
				if quoted := core.QuotedMsg(ctx); quoted != nil {
					text = strings.TrimSpace(quoted.GetConversation())
					if text == "" {
						text = strings.TrimSpace(quoted.GetExtendedTextMessage().GetText())
					}
				}
			}
			if text == "" {
				ctx.Reply(core.T().TTSUsage)
				return nil
			}
			lang := core.BotSettings.GetLanguage()
			if m := ttsLangRe.FindStringSubmatch(text); m != nil {
				lang = m[1]
				text = strings.TrimSpace(ttsLangRe.ReplaceAllString(text, ""))
			}
			if text == "" {
				ctx.Reply(core.T().TTSUsage)
				return nil
			}
			audio, err := fetchGoogleTTS(context.Background(), lang, text)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().TTSFailed, err.Error()))
				return nil
			}
			if err := sendTTSAudio(ctx, audio); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().TTSFailed, err.Error()))
				return nil
			}
			return nil
		},
	})
}
