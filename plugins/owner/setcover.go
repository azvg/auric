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

func setCoverUpload(ctx *core.Context, jpeg []byte, path string) (map[string]any, error) {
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
		Path:     path + token,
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
		return nil, fmt.Errorf("upload HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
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

func setCoverPictureIQ(ctx *core.Context, attrs waBinary.Attrs, content any) error {
	own := types.EmptyJID
	if ctx.Client.Store.ID != nil {
		own = ctx.Client.Store.ID.ToNonAD()
	}
	_, err := ctx.Client.DangerousInternals().SendIQ(context.Background(), whatsmeow.DangerousInfoQuery{
		Namespace: "w:profile:picture",
		Type:      "set",
		To:        types.ServerJID,
		Target:    own,
		Content: []waBinary.Node{{
			Tag:     "picture",
			Attrs:   attrs,
			Content: content,
		}},
	})
	return err
}

func setCoverNodeIQ(ctx *core.Context, namespace, tag string, attrs waBinary.Attrs, content any) error {
	own := types.EmptyJID
	if ctx.Client.Store.ID != nil {
		own = ctx.Client.Store.ID.ToNonAD()
	}
	_, err := ctx.Client.DangerousInternals().SendIQ(context.Background(), whatsmeow.DangerousInfoQuery{
		Namespace: namespace,
		Type:      "set",
		To:        types.ServerJID,
		Target:    own,
		Content: []waBinary.Node{{
			Tag:     tag,
			Attrs:   attrs,
			Content: content,
		}},
	})
	return err
}

func setCoverShortErr(err error) string {
	msg := err.Error()
	if len(msg) > 160 {
		msg = msg[:160]
	}
	return msg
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
	var results []string
	record := func(name string, err error) bool {
		if err == nil {
			results = append(results, name+": OK")
			return true
		}
		results = append(results, name+": "+setCoverShortErr(err))
		return false
	}
	upload, err := setCoverUpload(ctx, data, "/pps/biz-cover-photo/")
	if err == nil {
		if record("biz cover", setCoverBizIQ(ctx, upload)) {
			ctx.Reply(core.T().SetCoverDone)
			return nil
		}
	} else {
		record("biz upload", err)
	}
	if record("picture type=cover", setCoverPictureIQ(ctx, waBinary.Attrs{"type": "cover"}, data)) {
		ctx.Reply(core.T().SetCoverDone)
		return nil
	}
	if record("picture type=cover_photo", setCoverPictureIQ(ctx, waBinary.Attrs{"type": "cover_photo"}, data)) {
		ctx.Reply(core.T().SetCoverDone)
		return nil
	}
	coverUpload, err := setCoverUpload(ctx, data, "/pps/cover-photo/")
	if err == nil {
		if record("cover-photo upload + biz IQ", setCoverBizIQ(ctx, coverUpload)) {
			ctx.Reply(core.T().SetCoverDone)
			return nil
		}
		fbid, hasID := coverUpload["fbid"]
		token, hasToken := coverUpload["meta_hmac"]
		ts, hasTS := coverUpload["ts"]
		if hasID && hasToken && hasTS {
			attrs := waBinary.Attrs{"id": fmt.Sprint(fbid), "op": "update", "token": fmt.Sprint(token), "ts": fmt.Sprint(ts)}
			if record("cover_photo node IQ", setCoverNodeIQ(ctx, "w:profile:picture", "cover_photo", attrs, nil)) {
				ctx.Reply(core.T().SetCoverDone)
				return nil
			}
		} else {
			record("cover-photo upload fields", fmt.Errorf("missing fbid/meta_hmac/ts"))
		}
	} else {
		record("cover-photo upload", err)
	}
	if record("picture cover category", setCoverPictureIQ(ctx, waBinary.Attrs{"type": "cover", "category": "cover_photo"}, data)) {
		ctx.Reply(core.T().SetCoverDone)
		return nil
	}
	record("cover_photo raw IQ", setCoverNodeIQ(ctx, "w:profile:picture", "cover_photo", waBinary.Attrs{"type": "image"}, data))
	var numbered []string
	for i, result := range results {
		numbered = append(numbered, fmt.Sprintf("%d. %s", i+1, result))
	}
	ctx.Reply(core.T().SetCoverFailed + "\n" + fmt.Sprintf(core.T().SetCoverDebug, strings.Join(numbered, "\n")))
	return nil
}
