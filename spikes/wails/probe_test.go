package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSQLiteReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "probe.sqlite")
	db, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	service := &ProbeService{db: db, path: path}
	t.Cleanup(func() { db.Close() })
	var invalid inputError
	if _, err := service.Save("  "); !errors.As(err, &invalid) || invalid.Code != "EMPTY_TEXT" {
		t.Fatalf("expected EMPTY_TEXT, got %v", err)
	}
	record, err := service.Save("  phase05 日本語  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	service.db = reopened
	snapshot, err := service.Read()
	if err != nil || record.ID < 1 || record.Text != "phase05 日本語" ||
		len(snapshot.Records) != 1 || snapshot.Records[0] != record {
		t.Fatalf("unexpected reloaded snapshot %+v, error %v", snapshot, err)
	}
}
