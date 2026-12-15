package owner

import (
	"auric/plugins/core"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "setcover",
		IsSudo:   true,
		Category: "owner",
		Func:     setCoverCmd,
	})
}

func setCoverNodeText(node *waBinary.Node) string {
	if node == nil {
		return "no response"
	}
	var sb strings.Builder
	writeCoverNode(&sb, node, 0)
	text := strings.TrimSpace(sb.String())
	if len(text) > 600 {
		text = text[:600]
	}
	return text
}

func writeCoverNode(sb *strings.Builder, node *waBinary.Node, depth int) {
	sb.WriteString(strings.Repeat("  ", depth))
	sb.WriteString(node.Tag)
	keys := make([]string, 0, len(node.Attrs))
	for key := range node.Attrs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(sb, " %s=%v", key, node.Attrs[key])
	}
	sb.WriteString("\n")
	for _, child := range node.GetChildren() {
		writeCoverNode(sb, &child, depth+1)
	}
}

func setCoverUpload(ctx *core.Context, jpeg []byte) (map[string]any, string, error) {
	internal := ctx.Client.DangerousInternals()
	mediaConn, err := internal.RefreshMediaConn(context.Background(), false)
	if err != nil {
		return nil, "", err
	}
	if len(mediaConn.Hosts) == 0 {
		return nil, "", fmt.Errorf("no media hosts")
	}
	hash := sha256.Sum256(jpeg)
	token := base64.RawURLEncoding.EncodeToString(hash[:])
	uploadURL := url.URL{
		Scheme:   "https",
		Host:     mediaConn.Hosts[0].Hostname,
		Path:     "/pps/biz-cover-photo/" + token,
		RawQuery: url.Values{"auth": {mediaConn.Auth}, "token": {token}}.Encode(),
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, uploadURL.String(), bytes.NewReader(jpeg))
	if err != nil {
		return nil, "", err
	}
	req.ContentLength = int64(len(jpeg))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Origin", "https://web.whatsapp.com")
	if userAgent := internal.GetUserAgent(); userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return nil, "", err
	}
	summary := fmt.Sprintf("upload HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	if resp.StatusCode != http.StatusOK {
		return nil, summary, fmt.Errorf("upload failed")
	}
	var parsed map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err != nil {
		return nil, summary, err
	}
	return parsed, summary, nil
}

func setCoverBizIQ(ctx *core.Context, upload map[string]any) (string, error) {
	fbid, hasID := upload["fbid"]
	token, hasToken := upload["meta_hmac"]
	ts, hasTS := upload["ts"]
	if !hasID || !hasToken || !hasTS {
		return "", fmt.Errorf("upload response missing fbid/meta_hmac/ts")
	}
	resp, err := ctx.Client.DangerousInternals().SendIQ(context.Background(), whatsmeow.DangerousInfoQuery{
		Namespace: "w:biz",
		Type:      "set",
		To:        types.ServerJID,
		Content: []waBinary.Node{{
			Tag:   "business_profile",
			Attrs: waBinary.Attrs{"v": "3", "mutation_type": "delta"},
			Content: []waBinary.Node{{
				Tag: "cover_photo",
				Attrs: waBinary.Attrs{
					"id":    fmt.Sprint(fbid),
					"op":    "update",
					"token": fmt.Sprint(token),
					"ts":    fmt.Sprint(ts),
				},
			}},
		}},
	})
	if err != nil {
		return "", err
	}
	return setCoverNodeText(resp), nil
}

func setCoverPictureIQ(ctx *core.Context, jpeg []byte, pictureType string) (string, error) {
	resp, err := ctx.Client.DangerousInternals().SendIQ(context.Background(), whatsmeow.DangerousInfoQuery{
		Namespace: "w:profile:picture",
		Type:      "set",
		To:        types.ServerJID,
		Content: []waBinary.Node{{
			Tag:     "picture",
			Attrs:   waBinary.Attrs{"type": pictureType},
			Content: jpeg,
		}},
	})
	if err != nil {
		return "", err
	}
	return setCoverNodeText(resp), nil
}

func setCoverCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil || quoted.GetImageMessage() == nil {
		ctx.Reply(core.T().SetCoverUsage)
		return nil
	}
	data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().SetCoverResult, "download: "+err.Error()))
		return nil
	}
	if jpeg, convErr := fullPPConvert(data); convErr == nil {
		data = jpeg
	}
	var results []string
	upload, summary, uploadErr := setCoverUpload(ctx, data)
	if uploadErr != nil {
		results = append(results, "1. biz-cover-photo upload: "+summary+" "+uploadErr.Error())
	} else {
		results = append(results, "1. biz-cover-photo upload: "+summary)
		if text, iqErr := setCoverBizIQ(ctx, upload); iqErr != nil {
			results = append(results, "2. w:biz cover_photo IQ: "+iqErr.Error())
		} else {
			results = append(results, "2. w:biz cover_photo IQ: OK\n"+text)
			ctx.Reply(fmt.Sprintf(core.T().SetCoverResult, strings.Join(results, "\n")))
			return nil
		}
	}
	for _, pictureType := range []string{"cover", "cover_photo"} {
		label := fmt.Sprintf("%d. picture type=%s IQ: ", len(results)+1, pictureType)
		if text, iqErr := setCoverPictureIQ(ctx, data, pictureType); iqErr != nil {
			results = append(results, label+iqErr.Error())
		} else {
			results = append(results, label+"OK\n"+text)
			break
		}
	}
	ctx.Reply(fmt.Sprintf(core.T().SetCoverResult, strings.Join(results, "\n")))
	return nil
}
