package owner

import (
	"auric/plugins/core"
	"database/sql"
	"testing"

	"go.mau.fi/whatsmeow/types"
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

func fakeChatJID() types.JID {
	return types.NewJID("120363011111111111", types.GroupServer)
}
