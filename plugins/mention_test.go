package plugins

import (
	"testing"
)

func TestMentionsBot(t *testing.T) {
	cases := []struct {
		name     string
		mentions []string
		quoted   string
		botUser  string
		want     bool
	}{
		{"direct mention by PN", []string{"923001234567@s.whatsapp.net"}, "", "923001234567", true},
		{"mention of someone else", []string{"9999999999@s.whatsapp.net"}, "", "923001234567", false},
		{"mention by LID matching bot", []string{"123456789@lid"}, "", "123456789", true},
		{"reply to bot", nil, "923001234567@s.whatsapp.net", "923001234567", true},
		{"reply to someone else", nil, "9999999999@s.whatsapp.net", "923001234567", false},
		{"no mention, no quote", nil, "", "923001234567", false},
		{"empty bot user", []string{"923001234567@s.whatsapp.net"}, "", "", false},
		{"mention plus other users", []string{"111@s.whatsapp.net", "923001234567@s.whatsapp.net"}, "", "923001234567", true},
	}
	for _, c := range cases {
		if got := mentionsBot(c.mentions, c.quoted, c.botUser); got != c.want {
			t.Errorf("%s: mentionsBot = %v, want %v", c.name, got, c.want)
		}
	}
}

func resetMentionCache(t *testing.T) {
	t.Helper()
	mentionMu.Lock()
	mentionText = ""
	mentionLoaded = false
	mentionMu.Unlock()
}

func TestMentionTextRoundTrip(t *testing.T) {
	setupNotesTestDB(t)
	resetMentionCache(t)

	if got := getMentionText(); got != "" {
		t.Fatalf("expected empty mention text, got %q", got)
	}
	if err := setMentionText("Yes, how can I help?"); err != nil {
		t.Fatalf("setMentionText: %v", err)
	}
	if got := getMentionText(); got != "Yes, how can I help?" {
		t.Fatalf("getMentionText = %q", got)
	}
	if err := setMentionText("New reply"); err != nil {
		t.Fatalf("setMentionText overwrite: %v", err)
	}
	if got := getMentionText(); got != "New reply" {
		t.Fatalf("getMentionText after overwrite = %q", got)
	}
	if err := clearMentionText(); err != nil {
		t.Fatalf("clearMentionText: %v", err)
	}
	if got := getMentionText(); got != "" {
		t.Fatalf("expected empty after clear, got %q", got)
	}
}

func TestSeenDM(t *testing.T) {
	setupNotesTestDB(t)
	user := "923001234567@s.whatsapp.net"

	if hasSeenDM(user) {
		t.Fatal("user should not be seen yet")
	}
	markSeenDM(user)
	if !hasSeenDM(user) {
		t.Fatal("user should be seen after marking")
	}
	markSeenDM(user)
	if !hasSeenDM(user) {
		t.Fatal("user should still be seen")
	}
	if hasSeenDM("9999999999@s.whatsapp.net") {
		t.Fatal("other user should not be seen")
	}
}
