package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/storage"
)

func portableFixture(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, previewDir)
	for _, dir := range []string{"WebView2", "covers"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"潮鸣 Beta.exe", "潮鸣备份.exe", "CoastLibrary/WebView2/preferences", "CoastLibrary/covers/picture.png"} {
		if err := os.WriteFile(filepath.Join(base, path), []byte(path), 0600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := storage.Open(t.Context(), filepath.Join(root, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO works(title,created_at_utc_ms) VALUES('真实导入测试',42)"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	initial, note := "", "第一页"
	if _, err = storage.Journal(t.Context(), root, "1", 42, &initial, &note); err != nil {
		t.Fatal(err)
	}
	return base
}

func TestPortableUpgradeAndRecover(t *testing.T) {
	base := portableFixture(t)
	ctx := t.Context()
	count := func(want int) {
		list, err := os.ReadDir(filepath.Join(base, PortableBackups))
		if err != nil || len(list) != want {
			t.Fatalf("snapshots %d expected %d: %v", len(list), want, err)
		}
	}
	requireNote := func(dir, want string) {
		t.Helper()
		got, err := storage.Journal(ctx, dir, "1", 42, nil, nil)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
		for _, file := range []string{"WebView2/preferences", "covers/picture.png"} {
			if b, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(b) != "CoastLibrary/"+file {
				t.Fatal(string(b), err)
			}
		}
	}
	open := func(build string) *PortableSession {
		s, err := PreparePortable(base, build)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Ready(); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open("beta-1")
	count(1)
	if _, err := PreparePortable(base, "beta-2"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, err := BackupPortable(base); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	folder := filepath.Join(base, PortableData)
	old, next := "第一页", "第二页"
	requireNote(folder, old)
	if _, err := storage.Journal(ctx, folder, "1", 42, &old, &next); err != nil {
		t.Fatal(err)
	}
	requireNote(filepath.Join(base, previewDir), old)
	s.Close()
	open("beta-1").Close()
	count(1)
	open("beta-2").Close()
	count(2)
	requireNote(folder, next)
	snap, err := BackupPortable(base)
	if err != nil {
		t.Fatal(err)
	}
	count(3)
	third := "第三页"
	if _, err = storage.Journal(ctx, folder, "1", 42, &next, &third); err != nil {
		t.Fatal(err)
	}
	restored, err := RecoverPortable(base, snap)
	if err != nil {
		t.Fatal(err)
	}
	requireNote(filepath.Join(restored, PortableData), next)
	requireNote(folder, third)
	if _, err = BackupPortable(restored); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(snap, PortableData, "WebView2/preferences"), []byte("altered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = RecoverPortable(base, snap); err == nil {
		t.Fatal("corrupt backup accepted")
	}
	requireNote(folder, third)
	if err = os.Rename(folder, folder+"-absent"); err != nil {
		t.Fatal(err)
	}
	if _, err = PreparePortable(base, "beta-3"); !errors.Is(err, ErrNoLibrary) {
		t.Fatal("reimported stale preview", err)
	}
}

func TestPortableUnsafeSourceStopsBeforePublication(t *testing.T) {
	for _, test := range []string{"missing database", "missing pointer", "corrupt notes", "unsupported schema", "wrong schema", "old app active", "destination blocked", "interrupted tracking"} {
		t.Run(test, func(t *testing.T) {
			base := portableFixture(t)
			root := filepath.Join(base, previewDir)
			path := filepath.Join(root, DatabaseName)
			var err error
			switch test {
			case "missing database":
				err = os.Remove(path)
			case "missing pointer":
				dir := filepath.Join(root, generations)
				if err = os.Mkdir(dir, 0700); err == nil {
					err = os.WriteFile(filepath.Join(dir, "gen-12345678901234567890123456789012.ready"), nil, 0600)
				}
			case "corrupt notes":
				err = os.WriteFile(filepath.Join(root, "journal.sqlite"), []byte("bad"), 0600)
			case "unsupported schema", "wrong schema":
				db, e := storage.Open(t.Context(), path)
				if e != nil {
					t.Fatal(e)
				}
				sql := "PRAGMA user_version=9"
				if test == "wrong schema" {
					sql = "DROP TABLE manual_play_records"
				}
				_, err = db.Exec(sql)
				db.Close()
			case "old app active":
				lease, e := OpenLease(root)
				if e != nil {
					t.Fatal(e)
				}
				defer lease.Close()
			case "destination blocked":
				err = os.WriteFile(filepath.Join(base, PortableBackups), []byte("not a folder"), 0600)
			case "interrupted tracking":
				db, e := storage.Open(t.Context(), path)
				if e != nil {
					t.Fatal(e)
				}
				_, err = db.Exec("INSERT INTO launches(work_id,token,phase,owner_pid,owner_created) VALUES(1,'11111111111111111111111111111111','starting',1,1)")
				db.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = PreparePortable(base, "new"); err == nil {
				t.Fatal("unsafe start")
			}
			for _, name := range []string{PortableData, betaState} {
				if _, err = os.Stat(filepath.Join(base, name)); !os.IsNotExist(err) {
					t.Fatal(name, err)
				}
			}
			if list, _ := os.ReadDir(filepath.Join(base, PortableBackups)); len(list) > 0 {
				t.Fatal("published partial snapshot")
			}
		})
	}
}

func TestPortableFreshOnlyOnExplicitCreate(t *testing.T) {
	base := t.TempDir()
	if !CanCreatePortable(base) {
		t.Fatal("empty directory rejected")
	}
	if _, err := PreparePortable(base, "a"); !errors.Is(err, ErrNoLibrary) {
		t.Fatal(err)
	}
	s, err := CreatePortable(base, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Ready(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if CanCreatePortable(base) {
		t.Fatal("fresh setup offered for existing data")
	}
	if _, err = CreatePortable(base, "b"); err == nil {
		t.Fatal("replaced existing data")
	}
	snap, err := BackupPortable(base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = PreparePortable(snap, "a"); err == nil {
		t.Fatal("used backup as live data")
	}
}

func TestPortableWALAndActiveGeneration(t *testing.T) {
	base := portableFixture(t)
	root := filepath.Join(base, previewDir)
	gen := "gen-0123456789abcdef0123456789abcdef"
	dir := filepath.Join(root, generations, gen)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{DatabaseName, "journal.sqlite", "covers"} {
		if err := os.Rename(filepath.Join(root, name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, pointerName), []byte(gen+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PreparePortable(base, "test"); err == nil {
		t.Fatal("missing generation metadata")
	}
	if err := os.WriteFile(dir+".ready", nil, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(dir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := PreparePortable(base, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	active, err := ActiveDirectory(t.Context(), filepath.Join(base, PortableData))
	if err != nil || filepath.Base(active) != gen {
		t.Fatal(active, err)
	}
	if note, err := storage.Journal(t.Context(), active, "1", 42, nil, nil); err != nil || note != "第一页" {
		t.Fatal(note, err)
	}
}
