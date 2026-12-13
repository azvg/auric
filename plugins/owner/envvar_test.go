package owner

import (
	"auric/plugins/core"
	"os"
	"strings"
	"testing"
)

func TestUpdateEnvFile_AtomicAndPrivate(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := updateEnvFile("BOT_MODE", "private"); err != nil {
		t.Fatalf("updateEnvFile: %v", err)
	}
	data, err := os.ReadFile(".env")
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	if !strings.Contains(string(data), "BOT_MODE=private") {
		t.Fatalf(".env missing BOT_MODE=private: %q", string(data))
	}
	info, err := os.Stat(".env")
	if err != nil {
		t.Fatalf("stat .env: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf(".env mode = %o, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(".env.tmp-"); err == nil {
		t.Fatal("temp file left behind")
	}

	if err := updateEnvFile("BOT_MODE", "public"); err != nil {
		t.Fatalf("updateEnvFile: %v", err)
	}
	data, _ = os.ReadFile(".env")
	if n := strings.Count(string(data), "BOT_MODE="); n != 1 {
		t.Fatalf("BOT_MODE appears %d times, want 1: %q", n, string(data))
	}
	if !strings.Contains(string(data), "BOT_MODE=public") {
		t.Fatalf(".env missing BOT_MODE=public: %q", string(data))
	}

	if err := updateEnvFile("BOT_MODE", ""); err != nil {
		t.Fatalf("updateEnvFile: %v", err)
	}
	data, _ = os.ReadFile(".env")
	if strings.Contains(string(data), "BOT_MODE=") {
		t.Fatalf("BOT_MODE line still present: %q", string(data))
	}
}

func TestIsProtectedBanTarget(t *testing.T) {
	oldOwner := core.OwnerPhone
	oldResolver := core.LidResolver
	core.BotSettings.Lock()
	oldSudoers := append([]string(nil), core.BotSettings.Sudoers...)
	core.BotSettings.Unlock()
	defer func() {
		core.OwnerPhone = oldOwner
		core.LidResolver = oldResolver
		core.BotSettings.Lock()
		core.BotSettings.Sudoers = oldSudoers
		core.BotSettings.Unlock()
	}()

	core.InitLIDStore(nil, "111")
	core.BotSettings.AddSudo("222")

	if !isProtectedBanTarget("111", "") {
		t.Error("owner phone should be a protected ban target")
	}
	if !isProtectedBanTarget("222", "") {
		t.Error("sudoer phone should be a protected ban target")
	}
	if isProtectedBanTarget("333", "") {
		t.Error("ordinary user should not be a protected ban target")
	}
	if isProtectedBanTarget("", "") {
		t.Error("empty target should not be a protected ban target")
	}
}
