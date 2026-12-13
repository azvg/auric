package owner

import (
	_ "auric/plugins/media"
	_ "auric/plugins/sticker"
	_ "auric/plugins/utility"
	"testing"
)

func TestValidCustomCmdName(t *testing.T) {
	valid := []string{"rules", "my-cmd_1", "a", "ABC123"}
	for _, n := range valid {
		if !validCustomCmdName(n) {
			t.Errorf("validCustomCmdName(%q) = false", n)
		}
	}
	invalid := []string{"", "has space", "with.dot", "toolongname01234567890123456789012", "emoji😀", "UPPER CASE"}
	for _, n := range invalid {
		if validCustomCmdName(n) {
			t.Errorf("validCustomCmdName(%q) = true", n)
		}
	}
}

func TestCustomCmdShadow(t *testing.T) {
	for _, name := range []string{"ping", "menu", "weather", "note", "sticker"} {
		if !customCmdShadowed(name) {
			t.Errorf("customCmdShadowed(%q) = false, want true (built-in)", name)
		}
	}
	for _, name := range []string{"group", "utility", "owner", "media"} {
		if !customCmdShadowed(name) {
			t.Errorf("customCmdShadowed(%q) = false, want true (category)", name)
		}
	}
	for _, name := range []string{"rules", "welcome-msg", "faq2"} {
		if customCmdShadowed(name) {
			t.Errorf("customCmdShadowed(%q) = true, want false", name)
		}
	}
}

func TestRenderCustomCmdText(t *testing.T) {
	got := renderCustomCmdText("Hello {sender}, welcome!", "Alice", "12345")
	if got != "Hello Alice, welcome!" {
		t.Errorf("renderCustomCmdText = %q", got)
	}
	got = renderCustomCmdText("Hi {sender}!", "", "98765")
	if got != "Hi 98765!" {
		t.Errorf("renderCustomCmdText fallback = %q", got)
	}
	got = renderCustomCmdText("static text", "Bob", "111")
	if got != "static text" {
		t.Errorf("renderCustomCmdText = %q", got)
	}
	got = renderCustomCmdText("{sender} and {sender}", "Bo", "222")
	if got != "Bo and Bo" {
		t.Errorf("renderCustomCmdText = %q", got)
	}
}

func TestCustomCmdCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()

	if _, ok, err := getCustomCmd(chat, "rules"); err != nil || ok {
		t.Fatalf("expected missing command, ok=%v err=%v", ok, err)
	}
	if err := saveCustomCmd(chat, "Rules", "Be kind, {sender}!"); err != nil {
		t.Fatalf("saveCustomCmd: %v", err)
	}
	text, ok, err := getCustomCmd(chat, "rules")
	if err != nil || !ok || text != "Be kind, {sender}!" {
		t.Fatalf("getCustomCmd: text=%q ok=%v err=%v", text, ok, err)
	}
	if err := saveCustomCmd(chat, "rules", "Updated rules"); err != nil {
		t.Fatalf("saveCustomCmd overwrite: %v", err)
	}
	text, _, _ = getCustomCmd(chat, "RULES")
	if text != "Updated rules" {
		t.Fatalf("expected overwritten text, got %q", text)
	}
	if err := saveCustomCmd(chat, "faq", "Ask the admins"); err != nil {
		t.Fatalf("saveCustomCmd faq: %v", err)
	}
	names, err := listCustomCmds(chat)
	if err != nil {
		t.Fatalf("listCustomCmds: %v", err)
	}
	if len(names) != 2 || names[0] != "faq" || names[1] != "rules" {
		t.Fatalf("expected sorted [faq rules], got %v", names)
	}
	deleted, err := deleteCustomCmd(chat, "rules")
	if err != nil || !deleted {
		t.Fatalf("deleteCustomCmd: deleted=%v err=%v", deleted, err)
	}
	deleted, err = deleteCustomCmd(chat, "rules")
	if err != nil || deleted {
		t.Fatalf("second delete should report false, deleted=%v err=%v", deleted, err)
	}
	other := "9999999999@s.whatsapp.net"
	if _, ok, _ := getCustomCmd(other, "faq"); ok {
		t.Fatal("custom commands leaked across chats")
	}
}
