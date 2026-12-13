package group

import (
	"fmt"
	"sync"
	"testing"
)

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
