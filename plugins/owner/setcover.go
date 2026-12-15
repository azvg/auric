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

func setCoverUpload(ctx *core.Context, jpeg []byte) (map[string]any, error) {
	internal := ctx.Client.DangerousInternals()
	mediaConn, err := internal.RefreshMediaConn(context.Background(), false)
	if err != nil {
		return nil, err
	}
	if len(mediaConn.Hosts) == 0 {
		return nil, fmt.Errorf("no media hosts")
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
		return nil, err
	}
	req.ContentLength = int64(len(jpeg))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Origin", "https://web.whatsapp.com")
	if userAgent := internal.GetUserAgent(); userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upload failed: %d", resp.StatusCode)
	}
	var parsed map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func setCoverBizIQ(ctx *core.Context, upload map[string]any) error {
	fbid, hasID := upload["fbid"]
	token, hasToken := upload["meta_hmac"]
	ts, hasTS := upload["ts"]
	if !hasID || !hasToken || !hasTS {
		return fmt.Errorf("upload response missing fbid/meta_hmac/ts")
	}
	_, err := ctx.Client.DangerousInternals().SendIQ(context.Background(), whatsmeow.DangerousInfoQuery{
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
	return err
}

func setCoverCmd(ctx *core.Context) error {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil || quoted.GetImageMessage() == nil {
		ctx.Reply(core.T().SetCoverUsage)
		return nil
	}
	data, err := ctx.Client.Download(context.Background(), quoted.GetImageMessage())
	if err != nil {
		ctx.Reply(core.T().SetCoverFailed)
		return nil
	}
	if jpeg, convErr := fullPPConvert(data); convErr == nil {
		data = jpeg
	}
	upload, err := setCoverUpload(ctx, data)
	if err != nil {
		ctx.Reply(core.T().SetCoverFailed)
		return nil
	}
	if err := setCoverBizIQ(ctx, upload); err != nil {
		ctx.Reply(core.T().SetCoverFailed)
		return nil
	}
	ctx.Reply(core.T().SetCoverDone)
	return nil
}
