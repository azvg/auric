package download

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"
)

const apkMirrorBase = "https://www.apkmirror.com"
const apkMaxBytes = 100 * 1024 * 1024

var apkHTTPClient = &http.Client{Timeout: 45 * time.Second}

func init() {
	core.Register(&core.Command{Pattern: "apk", Category: "download", Func: apkCmd})
}

type apkResult struct {
	Title string
	URL   string
}

func apkGet(pageURL string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, pageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := apkHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("apkmirror returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func htmlAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func htmlHasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(htmlAttr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func htmlText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			sb.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(sb.String()), " ")
}

func htmlFindAll(n *html.Node, match func(*html.Node) bool, out *[]*html.Node) {
	if match(n) {
		*out = append(*out, n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		htmlFindAll(c, match, out)
	}
}

func parseApkSearchResults(pageHTML string) []apkResult {
	doc, err := html.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return nil
	}
	var titles []*html.Node
	htmlFindAll(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "h5" && htmlHasClass(n, "appRowTitle")
	}, &titles)
	var results []apkResult
	for _, h := range titles {
		var links []*html.Node
		htmlFindAll(h, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "a"
		}, &links)
		if len(links) == 0 {
			continue
		}
		href := htmlAttr(links[0], "href")
		title := htmlAttr(h, "title")
		if title == "" {
			title = htmlText(links[0])
		}
		if href == "" || title == "" {
			continue
		}
		if !strings.HasPrefix(href, "http") {
			href = apkMirrorBase + href
		}
		results = append(results, apkResult{Title: title, URL: href})
	}
	return results
}

func parseApkVariants(pageHTML string) []apkResult {
	doc, err := html.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return nil
	}
	var anchors []*html.Node
	htmlFindAll(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "a"
	}, &anchors)
	seen := map[string]bool{}
	var results []apkResult
	for _, a := range anchors {
		href := htmlAttr(a, "href")
		if href == "" || !strings.Contains(href, "/apk/") || !strings.HasSuffix(href, "download/") {
			continue
		}
		var badges []*html.Node
		htmlFindAll(a, func(n *html.Node) bool {
			return n.Type == html.ElementNode && htmlHasClass(n, "apkm-badge")
		}, &badges)
		if len(badges) == 0 {
			continue
		}
		if !strings.HasPrefix(href, "http") {
			href = apkMirrorBase + href
		}
		if seen[href] {
			continue
		}
		seen[href] = true
		title := htmlText(a)
		if title == "" {
			title = href
		}
		results = append(results, apkResult{Title: title, URL: href})
	}
	return results
}

func parseApkDownloadLink(pageHTML, pageURL string) string {
	doc, err := html.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return ""
	}
	var anchors []*html.Node
	htmlFindAll(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "a"
	}, &anchors)
	for _, a := range anchors {
		if htmlAttr(a, "id") == "download-link" {
			return resolveApkURL(htmlAttr(a, "href"), pageURL)
		}
	}
	for _, a := range anchors {
		href := htmlAttr(a, "href")
		if href != "" && (strings.Contains(href, "download.php?id=") || strings.Contains(href, "download/?key=")) {
			return resolveApkURL(href, pageURL)
		}
	}
	for _, a := range anchors {
		if htmlAttr(a, "rel") == "nofollow" {
			href := htmlAttr(a, "href")
			if href != "" && strings.Contains(href, "download") {
				return resolveApkURL(href, pageURL)
			}
		}
	}
	return ""
}

func resolveApkURL(href, base string) string {
	if href == "" {
		return ""
	}
	if strings.HasPrefix(href, "http") {
		return href
	}
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	if strings.HasPrefix(href, "/") {
		return apkMirrorBase + href
	}
	u, err := url.Parse(base)
	if err != nil {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return u.ResolveReference(ref).String()
}

func resolveApkDownload(pageURL string) (string, error) {
	target := pageURL
	for i := 0; i < 4; i++ {
		pageHTML, err := apkGet(target)
		if err != nil {
			return "", err
		}
		link := parseApkDownloadLink(pageHTML, target)
		if link == "" {
			return "", fmt.Errorf("download link not found on page")
		}
		if strings.Contains(link, "download.php?id=") || strings.Contains(link, "download/?key=") {
			return link, nil
		}
		target = link
	}
	return target, nil
}

func parseApkArgs(text string) (query string, indexes []int, ok bool) {
	parts := strings.Split(text, ",")
	query = strings.TrimSpace(parts[0])
	if query == "" {
		return "", nil, false
	}
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return "", nil, false
		}
		indexes = append(indexes, n)
	}
	return query, indexes, true
}

func apkCmd(ctx *core.Context) error {
	query, indexes, ok := parseApkArgs(ctx.Text)
	if !ok {
		ctx.Reply(core.T().ApkUsage)
		return nil
	}
	ctx.Reply(core.T().MediaProcessing)
	searchURL := apkMirrorBase + "/?post_type=app_release&searchtype=apk&s=" + url.QueryEscape(query) + "&bundles%5B%5D=apk_files"
	pageHTML, err := apkGet(searchURL)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	results := parseApkSearchResults(pageHTML)
	if len(results) == 0 {
		ctx.Reply(core.T().ApkNoResult)
		return nil
	}
	if len(indexes) == 0 {
		var sb strings.Builder
		limit := len(results)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			fmt.Fprintf(&sb, "%d. %s\n", i+1, results[i].Title)
		}
		sb.WriteString("\n")
		fmt.Fprintf(&sb, core.T().ApkListHint, query+",<number>")
		ctx.Reply(sb.String())
		return nil
	}
	releaseIdx := indexes[0] - 1
	if releaseIdx >= len(results) {
		ctx.Reply(core.T().ApkNoResult)
		return nil
	}
	variantURL := results[releaseIdx].URL
	variantsPage, err := apkGet(variantURL)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	variants := parseApkVariants(variantsPage)
	if len(variants) == 0 {
		if strings.HasSuffix(variantURL, "/") {
			variantURL += "download/"
		} else {
			variantURL += "-download/"
		}
		variants = []apkResult{{Title: results[releaseIdx].Title, URL: variantURL}}
	}
	if len(indexes) == 1 && len(variants) > 1 {
		var sb strings.Builder
		sb.WriteString(core.T().ApkVariantsHeader)
		limit := len(variants)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			fmt.Fprintf(&sb, "%d. %s\n", i+1, variants[i].Title)
		}
		sb.WriteString("\n")
		fmt.Fprintf(&sb, core.T().ApkListHint, fmt.Sprintf("%s,%d,<number>", query, indexes[0]))
		ctx.Reply(sb.String())
		return nil
	}
	variantIdx := 0
	if len(indexes) >= 2 {
		variantIdx = indexes[1] - 1
	}
	if variantIdx >= len(variants) {
		ctx.Reply(core.T().ApkNoVariant)
		return nil
	}
	downloadURL, err := resolveApkDownload(variants[variantIdx].URL)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	return sendApkFile(ctx, downloadURL, results[releaseIdx].Title)
}

func sendApkFile(ctx *core.Context, downloadURL, title string) error {
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	resp, err := apkHTTPClient.Do(req)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, fmt.Sprintf("HTTP %d", resp.StatusCode)))
		return nil
	}
	if resp.ContentLength > apkMaxBytes {
		ctx.Reply(fmt.Sprintf(core.T().ApkTooBig, resp.ContentLength/1024/1024))
		return nil
	}
	tmp, err := os.MkdirTemp("", "auric-apk-*")
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	defer os.RemoveAll(tmp)
	filename := "app.apk"
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if idx := strings.Index(cd, "filename="); idx >= 0 {
			filename = strings.Trim(strings.TrimSpace(cd[idx+9:]), "\"")
		}
	}
	if filename == "app.apk" {
		if u, err := url.Parse(downloadURL); err == nil {
			if base := filepath.Base(u.Path); base != "" && base != "/" {
				filename = base
			}
		}
	}
	if !strings.HasSuffix(strings.ToLower(filename), ".apk") {
		filename += ".apk"
	}
	filePath := filepath.Join(tmp, filename)
	f, err := os.Create(filePath)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	written, err := io.Copy(f, io.LimitReader(resp.Body, apkMaxBytes+1))
	_ = f.Close()
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	if written > apkMaxBytes {
		ctx.Reply(fmt.Sprintf(core.T().ApkTooBig, written/1024/1024))
		return nil
	}
	f, err = os.Open(filePath)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	defer f.Close()
	uploaded, err := ctx.Client.UploadReader(context.Background(), f, nil, whatsmeow.MediaDocument)
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().ApkFailed, err.Error()))
		return nil
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg: &waProto.Message{DocumentMessage: &waProto.DocumentMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Mimetype:      proto.String("application/vnd.android.package-archive"),
			FileName:      proto.String(filename),
			Caption:       proto.String(title),
		}},
		ID: ctx.Client.GenerateMessageID(),
	})
	return nil
}
