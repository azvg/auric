package download

import (
	"strings"
	"testing"
)

func TestParseApkArgs(t *testing.T) {
	q, idx, ok := parseApkArgs("whatsapp")
	if !ok || q != "whatsapp" || len(idx) != 0 {
		t.Fatalf("parseApkArgs whatsapp = %q, %v, %v", q, idx, ok)
	}
	q, idx, ok = parseApkArgs("whatsapp,2,1")
	if !ok || q != "whatsapp" || len(idx) != 2 || idx[0] != 2 || idx[1] != 1 {
		t.Fatalf("parseApkArgs whatsapp,2,1 = %q, %v, %v", q, idx, ok)
	}
	if _, _, ok := parseApkArgs("whatsapp,abc"); ok {
		t.Fatal("parseApkArgs with non-numeric index should fail")
	}
	if _, _, ok := parseApkArgs(""); ok {
		t.Fatal("parseApkArgs empty should fail")
	}
}

func TestParseApkFixtures(t *testing.T) {
	searchHTML := `<html><body>
<div class="appRow"><div class="table-row"><div class="table-cell"><div>
<h5 class="appRowTitle wrapText marginZero block-on-mobile" title="WhatsApp Messenger 2.25.1"><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/">WhatsApp</a></h5>
</div></div></div></div>
<div class="appRow"><div class="table-row"><div class="table-cell"><div>
<h5 class="appRowTitle wrapText marginZero block-on-mobile" title="WhatsApp Business"><a href="/apk/whatsapp-inc/whatsapp-business/">Business</a></h5>
</div></div></div></div>
</body></html>`
	results := parseApkSearchResults(searchHTML)
	if len(results) != 2 {
		t.Fatalf("search results = %d, want 2", len(results))
	}
	if results[0].Title != "WhatsApp Messenger 2.25.1" || !strings.HasPrefix(results[0].URL, "https://www.apkmirror.com/apk/") {
		t.Fatalf("first result = %+v", results[0])
	}

	variantHTML := `<html><body>
<div class="tab-pane"><div><div><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/download/">arm64-v8a <span class="apkm-badge">APK</span></a></div></div></div>
<div class="tab-pane"><div><div><a href="/apk/whatsapp-inc/whatsapp/whatsapp-2-25-1-android-apk-download/armeabi-v7a/download/">armeabi-v7a <span class="apkm-badge">APK</span></a></div></div></div>
</body></html>`
	variants := parseApkVariants(variantHTML)
	if len(variants) != 2 {
		t.Fatalf("variants = %d, want 2: %+v", len(variants), variants)
	}

	dlHTML := `<html><body><div class="center f-sm-50"><div><a id="download-link" href="https://www.apkmirror.com/wp-content/themes/APKMirror/download.php?id=12345">Download</a></div></div></body></html>`
	link := parseApkDownloadLink(dlHTML, "https://www.apkmirror.com/x-download/")
	if link != "https://www.apkmirror.com/wp-content/themes/APKMirror/download.php?id=12345" {
		t.Fatalf("download link = %q", link)
	}
	if got := resolveApkURL("/download/?key=abc", "https://www.apkmirror.com/x"); got != "https://www.apkmirror.com/download/?key=abc" {
		t.Fatalf("resolveApkURL = %q", got)
	}
}
