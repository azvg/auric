package sqlstore_test

import (
	"bytes"
	"context"
	"testing"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"

	"auric/store"
	"auric/store/sqlstore"
)

func putTestDevice(t *testing.T, c *sqlstore.Container) *store.Device {
	t.Helper()
	ctx := context.Background()
	dev := c.NewDevice()
	jid := types.NewJID("923001234567", types.DefaultUserServer)
	dev.ID = &jid
	dev.Account = &waAdv.ADVSignedDeviceIdentity{
		Details:             []byte{1},
		AccountSignature:    make([]byte, 64),
		AccountSignatureKey: make([]byte, 32),
		DeviceSignature:     make([]byte, 64),
	}
	if err := c.PutDevice(ctx, dev); err != nil {
		t.Fatalf("PutDevice: %v", err)
	}
	return dev
}

func tableExists(t *testing.T, c *sqlstore.Container, name string) bool {
	t.Helper()
	var count int
	err := c.DB().QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", name,
	).Scan(&count)
	if err != nil {
		t.Fatalf("sqlite_master query: %v", err)
	}
	return count == 1
}

func TestNCTSalt_TableExistsAfterUpgrade(t *testing.T) {
	c := newTestContainer(t)
	if !tableExists(t, c, "whatsmeow_nct_salt") {
		t.Error("whatsmeow_nct_salt table should exist after Upgrade")
	}
}

func TestNCTSalt_RoundTrip(t *testing.T) {
	c := newTestContainer(t)
	ctx := context.Background()

	dev := putTestDevice(t, c)
	if dev.NCTSalt == nil {
		t.Fatal("device.NCTSalt is nil after PutDevice; initializeDevice must wire it up")
	}

	salt, err := dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt (empty): %v", err)
	}
	if salt != nil {
		t.Errorf("GetNCTSalt (empty) = %x, want nil", salt)
	}

	want := []byte("test-salt-12345678901234567890")
	if err := dev.NCTSalt.PutNCTSalt(ctx, want); err != nil {
		t.Fatalf("PutNCTSalt: %v", err)
	}
	got, err := dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("GetNCTSalt = %x, want %x", got, want)
	}

	want2 := []byte("another-salt-1234567890123456")
	if err := dev.NCTSalt.PutNCTSalt(ctx, want2); err != nil {
		t.Fatalf("PutNCTSalt (upsert): %v", err)
	}
	got, err = dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt (upsert): %v", err)
	}
	if !bytes.Equal(got, want2) {
		t.Errorf("GetNCTSalt after upsert = %x, want %x", got, want2)
	}

	if err := dev.NCTSalt.DeleteNCTSalt(ctx); err != nil {
		t.Fatalf("DeleteNCTSalt: %v", err)
	}
	got, err = dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt after delete: %v", err)
	}
	if got != nil {
		t.Errorf("GetNCTSalt after delete = %x, want nil", got)
	}
}

func TestNCTSalt_DeviceFromDBHasNCTSalt(t *testing.T) {
	c := newTestContainer(t)
	ctx := context.Background()
	putTestDevice(t, c)

	jid := types.NewJID("923001234567", types.DefaultUserServer)
	dev, err := c.GetDevice(ctx, jid)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if dev == nil {
		t.Fatal("GetDevice returned nil")
	}
	if dev.NCTSalt == nil {
		t.Fatal("device loaded from DB has nil NCTSalt; initializeDevice must wire it up")
	}
	if err := dev.NCTSalt.PutNCTSalt(ctx, []byte("salt-from-db-device")); err != nil {
		t.Fatalf("PutNCTSalt via DB-loaded device: %v", err)
	}
	got, err := dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt via DB-loaded device: %v", err)
	}
	if !bytes.Equal(got, []byte("salt-from-db-device")) {
		t.Errorf("GetNCTSalt = %q, want %q", got, "salt-from-db-device")
	}
}

func TestNCTSalt_MigrationFromV14(t *testing.T) {
	c := newTestContainer(t)
	ctx := context.Background()

	if _, err := c.DB().ExecContext(ctx, "DROP TABLE whatsmeow_nct_salt"); err != nil {
		t.Fatalf("drop nct table: %v", err)
	}
	if _, err := c.DB().ExecContext(ctx, "UPDATE version SET version=14, compat=8"); err != nil {
		t.Fatalf("roll version back to 14: %v", err)
	}
	if tableExists(t, c, "whatsmeow_nct_salt") {
		t.Fatal("setup failed: nct table still exists after drop")
	}

	if err := c.Upgrade(ctx); err != nil {
		t.Fatalf("Upgrade from v14: %v", err)
	}
	if !tableExists(t, c, "whatsmeow_nct_salt") {
		t.Error("whatsmeow_nct_salt table should exist after upgrading a v14 DB")
	}
	var version int
	if err := c.DB().QueryRowContext(ctx, "SELECT version FROM version LIMIT 1").Scan(&version); err != nil {
		t.Fatalf("read version: %v", err)
	}
	if version != 15 {
		t.Errorf("version after upgrade = %d, want 15", version)
	}

	dev := putTestDevice(t, c)
	if dev.NCTSalt == nil {
		t.Fatal("device.NCTSalt is nil on migrated DB")
	}
	if err := dev.NCTSalt.PutNCTSalt(ctx, []byte("migrated-salt")); err != nil {
		t.Fatalf("PutNCTSalt on migrated DB: %v", err)
	}
	got, err := dev.NCTSalt.GetNCTSalt(ctx)
	if err != nil {
		t.Fatalf("GetNCTSalt on migrated DB: %v", err)
	}
	if !bytes.Equal(got, []byte("migrated-salt")) {
		t.Errorf("GetNCTSalt on migrated DB = %q, want %q", got, "migrated-salt")
	}
}
