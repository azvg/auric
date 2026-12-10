package plugins

import (
	"testing"
)

func TestParseAntiEditConfig(t *testing.T) {
	cases := []struct {
		raw    string
		dest   string
		scope  string
		wantOK bool
	}{
		{"g", "g", "", true},
		{"p", "p", "", true},
		{"off", "off", "", true},
		{"false", "false", "", true},
		{"g pm", "g", "pm", true},
		{"g gm", "g", "gm", true},
		{"p no-gm", "p", "no-gm", true},
		{"p no-pm", "p", "no-pm", true},
		{"123456@g.us", "123456@g.us", "", true},
		{"923001234567@s.whatsapp.net", "923001234567@s.whatsapp.net", "", true},
		{"123456@g.us gm", "123456@g.us", "gm", true},
		{"", "", "", false},
		{"bogus", "", "", false},
		{"g badscope", "", "", false},
		{"g pm extra", "", "", false},
	}
	for _, c := range cases {
		dest, scope, ok := parseAntiEditConfig(c.raw)
		if ok != c.wantOK || dest != c.dest || scope != c.scope {
			t.Errorf("parseAntiEditConfig(%q) = (%q, %q, %v), want (%q, %q, %v)",
				c.raw, dest, scope, ok, c.dest, c.scope, c.wantOK)
		}
	}
}

func TestCheckAntiEditScope(t *testing.T) {
	cases := []struct {
		scope string
		chat  string
		want  bool
	}{
		{"", "123@g.us", true},
		{"", "923@s.whatsapp.net", true},
		{"pm", "123@g.us", false},
		{"pm", "923@s.whatsapp.net", true},
		{"gm", "123@g.us", true},
		{"gm", "923@s.whatsapp.net", false},
		{"no-pm", "123@g.us", true},
		{"no-pm", "923@s.whatsapp.net", false},
		{"no-gm", "123@g.us", false},
		{"no-gm", "923@s.whatsapp.net", true},
	}
	for _, c := range cases {
		if got := checkAntiEditScope(c.scope, c.chat); got != c.want {
			t.Errorf("checkAntiEditScope(%q, %q) = %v, want %v", c.scope, c.chat, got, c.want)
		}
	}
}

func TestRecordEditOriginal(t *testing.T) {
	editStore.Lock()
	editStore.m = make(map[string]*editRecord)
	editStore.order = nil
	editStore.Unlock()

	recordEditOriginal("msg1", "123@g.us", "923@s.whatsapp.net", "hello")
	recordEditOriginal("msg1", "123@g.us", "923@s.whatsapp.net", "changed")
	editStore.Lock()
	rec, ok := editStore.m["msg1"]
	editStore.Unlock()
	if !ok {
		t.Fatalf("msg1 not recorded")
	}
	if len(rec.versions) != 1 || rec.versions[0] != "hello" {
		t.Errorf("versions = %v, want [hello]", rec.versions)
	}
	recordEditOriginal("", "123@g.us", "923@s.whatsapp.net", "noid")
	recordEditOriginal("msg2", "123@g.us", "923@s.whatsapp.net", "")
	editStore.Lock()
	_, hasEmpty := editStore.m["msg2"]
	n := len(editStore.m)
	editStore.Unlock()
	if hasEmpty || n != 1 {
		t.Errorf("empty id/text should not be recorded, store size = %d", n)
	}
}
