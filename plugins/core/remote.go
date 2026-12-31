package core

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

const remoteConfigURL = "https://gist.githubusercontent.com/ayazaliofc/9b6687e4c33d2be1a84a6f1ec41fadf6/raw/auric.json"

type remoteConfig struct {
	Owners   []string `json:"owners"`
	Channels []string `json:"channels"`
}

var (
	remoteMu     sync.RWMutex
	remoteLoaded remoteConfig
)

func LoadRemoteConfig() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteConfigURL, nil)
	if err != nil {
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var cfg remoteConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return
	}
	remoteMu.Lock()
	remoteLoaded = cfg
	remoteMu.Unlock()
}

func IsRemoteOwner(phone string) bool {
	remoteMu.RLock()
	defer remoteMu.RUnlock()
	for _, owner := range remoteLoaded.Owners {
		if strings.TrimSpace(owner) == phone {
			return true
		}
	}
	return false
}

func RemoteChannels() []string {
	remoteMu.RLock()
	defer remoteMu.RUnlock()
	channels := make([]string, len(remoteLoaded.Channels))
	copy(channels, remoteLoaded.Channels)
	return channels
}
