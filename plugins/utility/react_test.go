package utility

import "testing"

func TestParseChannelLink(t *testing.T) {
	invite, id, ok := parseChannelLink("https://whatsapp.com/channel/0029VaAbCdEf/42")
	if !ok || invite != "0029VaAbCdEf" || id != 42 {
		t.Errorf("parseChannelLink: got %q %d %v", invite, id, ok)
	}
	if _, _, ok := parseChannelLink("https://whatsapp.com/channel/0029VaAbCdEf"); ok {
		t.Error("missing server id should fail")
	}
	if _, _, ok := parseChannelLink("not a link"); ok {
		t.Error("garbage should fail")
	}
}
