package main

import (
	"database/sql"
	"strings"
	"testing"
)

func TestSavedMigration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy := strings.Replace(savedSchema, "entry_id,text,pos,lemma,reading,sense", "entry_id,text,pos,sense", 1)
	if _, err := db.Exec(legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO saved VALUES (1,1,'明日','明日','あす','tomorrow','明日',0,0,'now')"); err != nil {
		t.Fatal(err)
	}
	if err := initStore(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO saved VALUES (2,1,'明日','明日','みょうにち','tomorrow','明日',0,0,'now')"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM saved").Scan(&count); err != nil || count != 2 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}
