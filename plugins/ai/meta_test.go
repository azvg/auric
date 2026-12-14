package ai

import (
	"fmt"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func resetMetaState(t *testing.T) {
	t.Helper()
	metaMu.Lock()
	defer metaMu.Unlock()
	pendingReplies = make(map[string]metaPending)
	pendingOrder = nil
	sentMessageIDs = make(map[string]types.MessageID)
	lastProcessedResponse = make(map[string]string)
	responseOrder = nil
}

func TestResolveMetaTarget_SinglePendingFallback(t *testing.T) {
	resetMetaState(t)
	chat := types.NewJID("111", types.DefaultUserServer)
	rememberMetaRequest("msg1", chat)

	got, ok := resolveMetaTarget("")
	if !ok || got != chat {
		t.Fatalf("resolveMetaTarget(\"\") = (%v, %v), want (%v, true)", got, ok, chat)
	}
}

func TestResolveMetaTarget_QuotedStanzaWins(t *testing.T) {
	resetMetaState(t)
	chat1 := types.NewJID("111", types.DefaultUserServer)
	chat2 := types.NewJID("222", types.DefaultUserServer)
	rememberMetaRequest("msg1", chat1)
	rememberMetaRequest("msg2", chat2)

	got, ok := resolveMetaTarget("msg2")
	if !ok || got != chat2 {
		t.Fatalf("resolveMetaTarget(\"msg2\") = (%v, %v), want (%v, true)", got, ok, chat2)
	}
	got, ok = resolveMetaTarget("msg1")
	if !ok || got != chat1 {
		t.Fatalf("resolveMetaTarget(\"msg1\") = (%v, %v), want (%v, true)", got, ok, chat1)
	}
}

func TestResolveMetaTarget_AmbiguousFallsBackToLatest(t *testing.T) {
	resetMetaState(t)
	rememberMetaRequest("msg1", types.NewJID("111", types.DefaultUserServer))
	rememberMetaRequest("msg2", types.NewJID("222", types.DefaultUserServer))

	got, ok := resolveMetaTarget("")
	if !ok || got.User != "222" {
		t.Fatalf("resolveMetaTarget(\"\") = (%v, %v), want latest pending chat 222", got, ok)
	}
	got, ok = resolveMetaTarget("unknown")
	if !ok || got.User != "222" {
		t.Fatalf("resolveMetaTarget(\"unknown\") = (%v, %v), want latest pending chat 222", got, ok)
	}
}

func TestResolveMetaTarget_ExpiredPruned(t *testing.T) {
	resetMetaState(t)
	metaMu.Lock()
	pendingReplies["old"] = metaPending{chat: types.NewJID("111", types.DefaultUserServer), at: time.Now().Add(-11 * time.Minute)}
	pendingOrder = []string{"old"}
	metaMu.Unlock()

	if _, ok := resolveMetaTarget(""); ok {
		t.Fatal("expired pending request should have been pruned")
	}
}

func TestRememberMetaResponse_CapsMaps(t *testing.T) {
	resetMetaState(t)
	metaMu.Lock()
	defer metaMu.Unlock()
	for i := 0; i < metaResponseMax+10; i++ {
		rememberMetaResponse(fmt.Sprintf("res%d", i), types.MessageID("m"), "text")
	}
	if len(sentMessageIDs) > metaResponseMax || len(lastProcessedResponse) > metaResponseMax {
		t.Fatalf("response maps grew past cap: sent=%d last=%d", len(sentMessageIDs), len(lastProcessedResponse))
	}
}
