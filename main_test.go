package main

import (
	"os"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types/events"
)

func TestDbConfig_Default(t *testing.T) {
	os.Unsetenv("DATABASE_URL")
	dialect, addr := dbConfig()
	if dialect != "sqlite" {
		t.Fatalf("expected 'sqlite', got %q", dialect)
	}
	if !strings.Contains(addr, "database.db") {
		t.Fatalf("expected default db path in addr, got %q", addr)
	}
}

func TestDbConfig_SQLiteExplicit(t *testing.T) {
	os.Setenv("DATABASE_URL", "mybot.db")
	defer os.Unsetenv("DATABASE_URL")
	dialect, addr := dbConfig()
	if dialect != "sqlite" {
		t.Fatalf("expected 'sqlite', got %q", dialect)
	}
	if !strings.Contains(addr, "mybot.db") {
		t.Fatalf("expected 'mybot.db' in addr, got %q", addr)
	}
}

func TestDbConfig_SQLitePragmas(t *testing.T) {
	os.Setenv("DATABASE_URL", "test.db")
	defer os.Unsetenv("DATABASE_URL")
	_, addr := dbConfig()
	for _, pragma := range []string{"foreign_keys", "journal_mode", "busy_timeout"} {
		if !strings.Contains(addr, pragma) {
			t.Errorf("expected pragma %q in sqlite addr, got %q", pragma, addr)
		}
	}
}

func TestDbConfig_FilePrefix(t *testing.T) {
	os.Setenv("DATABASE_URL", "file:data/bot.db")
	defer os.Unsetenv("DATABASE_URL")
	dialect, addr := dbConfig()
	if dialect != "sqlite" {
		t.Fatalf("expected 'sqlite', got %q", dialect)
	}

	if strings.Count(addr, "file:") != 1 {
		t.Fatalf("expected exactly one 'file:' in addr, got %q", addr)
	}
}

func TestDbConfig_Postgres(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/mydb")
	defer os.Unsetenv("DATABASE_URL")
	dialect, addr := dbConfig()
	if dialect != "postgres" {
		t.Fatalf("expected 'postgres', got %q", dialect)
	}
	if addr != "postgres://user:pass@localhost:5432/mydb" {
		t.Fatalf("addr should be passed through unchanged, got %q", addr)
	}
}

func TestDbConfig_PostgresqlScheme(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgresql://user:pass@localhost/db")
	defer os.Unsetenv("DATABASE_URL")
	dialect, _ := dbConfig()
	if dialect != "postgres" {
		t.Fatalf("expected 'postgres' for postgresql:// scheme, got %q", dialect)
	}
}

func TestConnectionWatcher(t *testing.T) {
	w := newConnectionWatcher()

	if got := w.messageForEvent(&events.Connected{}); got != "" {
		t.Fatalf("initial Connected should print nothing, got %q", got)
	}
	if got := w.messageForEvent(&events.Disconnected{}); got != "Connection lost — reconnecting…" {
		t.Fatalf("Disconnected should print reconnecting note, got %q", got)
	}
	if got := w.messageForEvent(&events.Disconnected{}); got != "" {
		t.Fatalf("repeat Disconnected should print nothing, got %q", got)
	}
	if got := w.messageForEvent(&events.Connected{}); got != "Reconnected." {
		t.Fatalf("Connected after disconnect should print Reconnected., got %q", got)
	}
	if got := w.messageForEvent(&events.Connected{}); got != "" {
		t.Fatalf("second Connected should print nothing, got %q", got)
	}
	if got := w.messageForEvent("something else"); got != "" {
		t.Fatalf("unrelated event should print nothing, got %q", got)
	}
}

func TestConnectionWatcher_LoggedOut(t *testing.T) {
	w := newConnectionWatcher()
	if got := w.messageForEvent(&events.Disconnected{}); got == "" {
		t.Fatal("Disconnected should print something")
	}
	want := "Logged out of WhatsApp — pair again with: ./auric --phone-number <number>"
	if got := w.messageForEvent(&events.LoggedOut{}); got != want {
		t.Fatalf("LoggedOut should print %q, got %q", want, got)
	}
	if got := w.messageForEvent(&events.Connected{}); got != "" {
		t.Fatalf("Connected after LoggedOut should print nothing, got %q", got)
	}
}

func TestResolveSourceDir_FallsBackToWorkingDir(t *testing.T) {
	old := sourceDir
	sourceDir = ""
	defer func() { sourceDir = old }()
	got := resolveSourceDir()
	if got == "" {
		t.Fatal("expected a source dir, got empty")
	}
	if _, err := os.Stat(got + "/go.mod"); err != nil {
		t.Fatalf("resolved dir %q has no go.mod", got)
	}
}

func TestResolveSourceDir_UsesEmbeddedDir(t *testing.T) {
	old := sourceDir
	sourceDir = "/some/embedded/dir"
	defer func() { sourceDir = old }()
	if got := resolveSourceDir(); got != "/some/embedded/dir" {
		t.Fatalf("expected embedded dir, got %q", got)
	}
}
