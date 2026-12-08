package plugins

import (
	"testing"
	"time"
)

func TestParseReminderDuration(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"30s", 30 * time.Second, true},
		{"10m", 10 * time.Minute, true},
		{"2h", 2 * time.Hour, true},
		{"1d", 24 * time.Hour, true},
		{"1h30m", 90 * time.Minute, true},
		{"1d12h", 36 * time.Hour, true},
		{"1d30m", 24*time.Hour + 30*time.Minute, true},
		{"90s", 90 * time.Second, true},
		{"0s", 0, false},
		{"-5m", 0, false},
		{"", 0, false},
		{"abc", 0, false},
		{"10x", 0, false},
		{"1w", 0, false},
		{"d", 0, false},
	}
	for _, c := range cases {
		got, err := parseReminderDuration(c.in)
		if c.ok && err != nil {
			t.Errorf("parseReminderDuration(%q): unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("parseReminderDuration(%q): expected error, got %v", c.in, got)
		}
		if c.ok && got != c.want {
			t.Errorf("parseReminderDuration(%q): got %v, want %v", c.in, got, c.want)
		}
	}
}

func TestFormatReminderDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{45 * time.Second, "45s"},
		{90 * time.Second, "1m 30s"},
		{10 * time.Minute, "10m"},
		{2*time.Hour + 5*time.Minute, "2h 5m"},
		{26 * time.Hour, "1d 2h"},
		{48 * time.Hour, "2d"},
	}
	for _, c := range cases {
		if got := formatReminderDuration(c.in); got != c.want {
			t.Errorf("formatReminderDuration(%v): got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAddCancelReminder(t *testing.T) {
	r := addReminder(nil, fakeChatJID(), time.Hour, "test")
	if r == nil || r.id <= 0 {
		t.Fatal("addReminder returned nil/invalid reminder")
	}
	list := listReminders(fakeChatJID())
	if len(list) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(list))
	}
	if !cancelReminder(fakeChatJID(), r.id) {
		t.Fatal("cancelReminder failed")
	}
	if got := listReminders(fakeChatJID()); len(got) != 0 {
		t.Fatalf("expected 0 reminders after cancel, got %d", len(got))
	}
	if cancelReminder(fakeChatJID(), 999999) {
		t.Fatal("cancelReminder should fail for unknown id")
	}
}
