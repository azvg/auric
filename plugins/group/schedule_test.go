package group

import (
	"auric/plugins/core"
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
		got, err := core.ParseReminderDuration(c.in)
		if c.ok && err != nil {
			t.Errorf("core.ParseReminderDuration(%q): unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("core.ParseReminderDuration(%q): expected error, got %v", c.in, got)
		}
		if c.ok && got != c.want {
			t.Errorf("core.ParseReminderDuration(%q): got %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseDailyHHMM(t *testing.T) {
	cases := []struct {
		in   string
		hour int
		min  int
		ok   bool
	}{
		{"09:30", 9, 30, true},
		{"23:00", 23, 0, true},
		{"00:00", 0, 0, true},
		{"7:00", 0, 0, false},
		{"24:00", 0, 0, false},
		{"12:60", 0, 0, false},
		{"", 0, 0, false},
		{"abc", 0, 0, false},
		{"09:30:00", 0, 0, false},
	}
	for _, c := range cases {
		h, m, err := core.ParseDailyHHMM(c.in)
		if c.ok && err != nil {
			t.Errorf("core.ParseDailyHHMM(%q): unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("core.ParseDailyHHMM(%q): expected error, got %d:%d", c.in, h, m)
		}
		if c.ok && (h != c.hour || m != c.min) {
			t.Errorf("core.ParseDailyHHMM(%q): got %d:%d, want %d:%d", c.in, h, m, c.hour, c.min)
		}
	}
}

func TestNextDailyOccurrence(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		hour, min int
		want      time.Time
	}{
		{11, 0, time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC)},
		{9, 0, time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)},
		{10, 0, time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)},
		{10, 1, time.Date(2026, 12, 6, 10, 1, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		if got := core.NextDailyOccurrence(c.hour, c.min, now); !got.Equal(c.want) {
			t.Errorf("core.NextDailyOccurrence(%d:%02d, %v): got %v, want %v", c.hour, c.min, now, got, c.want)
		}
	}
}

func TestParseScheduleTarget(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		in   string
		want time.Time
		ok   bool
	}{
		{"10m", now.Add(10 * time.Minute), true},
		{"2h", now.Add(2 * time.Hour), true},
		{"1d", now.Add(24 * time.Hour), true},
		{"09:30", time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC), true},
		{"11:00", time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC), true},
		{"tomorrow 09:30", time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC), true},
		{"tomorrow 11:00", time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC), true},
		{"TOMORROW 08:00", time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC), true},
		{"tomorrow abc", time.Time{}, false},
		{"tomorrow", time.Time{}, false},
		{"abc", time.Time{}, false},
		{"", time.Time{}, false},
		{"0m", time.Time{}, false},
	}
	for _, c := range cases {
		got, err := core.ParseScheduleTarget(c.in, now)
		if c.ok && err != nil {
			t.Errorf("core.ParseScheduleTarget(%q): unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("core.ParseScheduleTarget(%q): expected error, got %v", c.in, got)
		}
		if c.ok && !got.Equal(c.want) {
			t.Errorf("core.ParseScheduleTarget(%q): got %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseScheduleArgs(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	target, text, err := parseScheduleArgs([]string{"10m", "hello", "world"}, now)
	if err != nil || text != "hello world" || !target.Equal(now.Add(10*time.Minute)) {
		t.Errorf("parseScheduleArgs duration: target=%v text=%q err=%v", target, text, err)
	}

	target, text, err = parseScheduleArgs([]string{"tomorrow", "09:00", "good", "morning"}, now)
	if err != nil || text != "good morning" || !target.Equal(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("parseScheduleArgs tomorrow: target=%v text=%q err=%v", target, text, err)
	}

	if _, _, err := parseScheduleArgs([]string{"10m"}, now); err == nil {
		t.Error("parseScheduleArgs without text should fail")
	}
	if _, _, err := parseScheduleArgs([]string{}, now); err == nil {
		t.Error("parseScheduleArgs without args should fail")
	}
	if _, _, err := parseScheduleArgs([]string{"tomorrow", "09:00"}, now); err == nil {
		t.Error("parseScheduleArgs tomorrow without text should fail")
	}
}

func TestScheduledMessageCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID()
	fireAt := time.Now().Add(time.Hour)

	id, err := saveScheduledMessage(chat, "111", "hello", fireAt)
	if err != nil {
		t.Fatalf("saveScheduledMessage: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive id, got %d", id)
	}
	list, err := listScheduledMessages(chat.String())
	if err != nil {
		t.Fatalf("listScheduledMessages: %v", err)
	}
	if len(list) != 1 || list[0].Text != "hello" || list[0].ID != id {
		t.Fatalf("listScheduledMessages = %+v", list)
	}
	if other, _ := listScheduledMessages("9999999999@s.whatsapp.net"); len(other) != 0 {
		t.Fatalf("expected no schedules in other chat, got %d", len(other))
	}
	deleted, err := deleteScheduledMessage(id)
	if err != nil || !deleted {
		t.Fatalf("deleteScheduledMessage: deleted=%v err=%v", deleted, err)
	}
	deleted, err = deleteScheduledMessage(id)
	if err != nil || deleted {
		t.Fatalf("second delete should report false, deleted=%v err=%v", deleted, err)
	}
}

func TestMuteScheduleCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()

	if err := saveMuteSchedule(chat, "mute", "23:00"); err != nil {
		t.Fatalf("saveMuteSchedule: %v", err)
	}
	if err := saveMuteSchedule(chat, "mute", "22:30"); err != nil {
		t.Fatalf("saveMuteSchedule overwrite: %v", err)
	}
	if err := saveMuteSchedule(chat, "unmute", "07:00"); err != nil {
		t.Fatalf("saveMuteSchedule unmute: %v", err)
	}
	scheds, err := getMuteSchedules(chat)
	if err != nil {
		t.Fatalf("getMuteSchedules: %v", err)
	}
	if scheds["mute"] != "22:30" || scheds["unmute"] != "07:00" {
		t.Fatalf("getMuteSchedules = %v", scheds)
	}
	deleted, err := deleteMuteSchedule(chat, "mute")
	if err != nil || !deleted {
		t.Fatalf("deleteMuteSchedule: deleted=%v err=%v", deleted, err)
	}
	scheds, _ = getMuteSchedules(chat)
	if _, ok := scheds["mute"]; ok {
		t.Fatal("mute schedule should be gone")
	}
	if scheds["unmute"] != "07:00" {
		t.Fatal("unmute schedule should be untouched")
	}
}

func TestArmCancelScheduledMessage(t *testing.T) {
	chat := fakeChatJID()
	armScheduledMessage(424242, chat, "test", time.Now().Add(time.Hour))
	schedMu.Lock()
	_, ok := schedTimers[424242]
	schedMu.Unlock()
	if !ok {
		t.Fatal("expected armed timer for id 424242")
	}
	cancelArmedMessage(424242)
	schedMu.Lock()
	_, ok = schedTimers[424242]
	schedMu.Unlock()
	if ok {
		t.Fatal("timer should be gone after cancel")
	}
}
