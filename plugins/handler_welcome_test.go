package plugins

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSafeGo_RecoversPanic(t *testing.T) {
	done := make(chan struct{})
	safeGo(func() {
		defer close(done)
		panic("boom")
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("safeGo function did not complete; panic was not recovered")
	}
}

func TestSafeGo_RunsNormally(t *testing.T) {
	done := make(chan struct{})
	safeGo(func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("safeGo function did not run")
	}
}

func TestGreetMaps_ConcurrentAccess(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			chat := fmt.Sprintf("racechat%d@g.us", n%2)
			for j := 0; j < 50; j++ {
				msg := fmt.Sprintf("hello %d", j)
				setGreet(welcomeChats, chat, defaultWelcomeMsg(), true, &msg)
				if s, ok := getGreet(welcomeChats, chat); !ok || !s.enabled {
					t.Errorf("expected enabled welcome greet for %s", chat)
					return
				}
				setGreet(goodbyeChats, chat, defaultGoodbyeMsg(), j%2 == 0, nil)
				getGreet(goodbyeChats, chat)
			}
		}(i)
	}
	wg.Wait()

	greetMu.Lock()
	delete(welcomeChats, "racechat0@g.us")
	delete(welcomeChats, "racechat1@g.us")
	delete(goodbyeChats, "racechat0@g.us")
	delete(goodbyeChats, "racechat1@g.us")
	greetMu.Unlock()
}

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
	oldOwner := ownerPhone
	oldResolver := lidResolver
	BotSettings.mu.Lock()
	oldSudoers := append([]string(nil), BotSettings.Sudoers...)
	BotSettings.mu.Unlock()
	defer func() {
		ownerPhone = oldOwner
		lidResolver = oldResolver
		BotSettings.mu.Lock()
		BotSettings.Sudoers = oldSudoers
		BotSettings.mu.Unlock()
	}()

	InitLIDStore(nil, "111")
	BotSettings.AddSudo("222")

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
