package utility

import (
	"auric/plugins/core"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func setupNotesTestDB(t *testing.T) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.InitDB(db, "sqlite"); err != nil {
		t.Fatalf("core.InitDB: %v", err)
	}
}

func TestNotesCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()

	if _, ok, err := getNote(chat, "wifi"); err != nil || ok {
		t.Fatalf("expected missing note, ok=%v err=%v", ok, err)
	}
	if err := saveNote(chat, "WiFi", "password123"); err != nil {
		t.Fatalf("saveNote: %v", err)
	}
	text, ok, err := getNote(chat, "wifi")
	if err != nil || !ok || text != "password123" {
		t.Fatalf("getNote: text=%q ok=%v err=%v", text, ok, err)
	}
	if err := saveNote(chat, "wifi", "newpass"); err != nil {
		t.Fatalf("saveNote overwrite: %v", err)
	}
	text, _, _ = getNote(chat, "WIFI")
	if text != "newpass" {
		t.Fatalf("expected overwritten text, got %q", text)
	}
	if err := saveNote(chat, "todo", "buy milk"); err != nil {
		t.Fatalf("saveNote todo: %v", err)
	}
	entries, err := listNotes(chat)
	if err != nil {
		t.Fatalf("listNotes: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 notes, got %d", len(entries))
	}
	if entries[0].Name != "todo" || entries[1].Name != "wifi" {
		t.Fatalf("expected sorted names todo,wifi got %v", entries)
	}
	deleted, err := deleteNote(chat, "wifi")
	if err != nil || !deleted {
		t.Fatalf("deleteNote: deleted=%v err=%v", deleted, err)
	}
	deleted, err = deleteNote(chat, "wifi")
	if err != nil || deleted {
		t.Fatalf("second delete should report false, deleted=%v err=%v", deleted, err)
	}
	if _, ok, _ := getNote(fakeChatJID().String(), "todo"); !ok {
		t.Fatal("expected todo in same chat")
	}
	other := "9999999999@s.whatsapp.net"
	if _, ok, _ := getNote(other, "todo"); ok {
		t.Fatal("notes leaked across chats")
	}
}

func TestValidNoteName(t *testing.T) {
	valid := []string{"wifi", "my-note_1", "a", "ABC123"}
	for _, n := range valid {
		if !validNoteName(n) {
			t.Errorf("validNoteName(%q) = false", n)
		}
	}
	invalid := []string{"", "has space", "with.dot", "toolongname01234567890123456789012", "emoji😀"}
	for _, n := range invalid {
		if validNoteName(n) {
			t.Errorf("validNoteName(%q) = true", n)
		}
	}
}
