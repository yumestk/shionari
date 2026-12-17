package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const prefix = storage.TablePrefix

type fixture struct {
	s        Store
	db       *sql.DB
	zip      string
	external map[string][32]byte
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	external, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(root, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := fixture{s: Store{Root: root, Active: root, Version: "0.1.0-dev"}, db: db,
		zip: filepath.Join(external, "备份.zip"), external: map[string][32]byte{}}
	path := filepath.Join(external, "合成 游戏.exe")
	saves := filepath.Join(external, "save.dat")
	picture := filepath.Join(external, "封面.png")
	im := image.NewRGBA(image.Rect(0, 0, 20, 12))
	im.Set(1, 1, color.RGBA{107, 167, 199, 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, im); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{path: []byte("synthetic EXE"), saves: []byte("synthetic save"), picture: pngData.Bytes()} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		f.external[name] = sha256.Sum256(data)
	}
	lib := library.New(db, root)
	for i, title := range []string{"灯台へ", "夜の海"} {
		work, err := lib.CreateImported(t.Context(), library.WorkInput{Title: title, LaunchPath: &path, Favorite: i == 0,
			Progress: []string{"completed", "playing"}[i]}, &library.VNDBMetadata{ID: "v9", OriginalTitle: "潮の音", Aliases: []string{"海へ"}, Developers: []string{"Studio"}, Released: "2026"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lib.SetCover(t.Context(), work.ID, picture); err != nil {
			t.Fatal(err)
		}
		if _, err := lib.SetBackground(t.Context(), work.ID, picture); err != nil {
			t.Fatal(err)
		}
	}
	// Feed only concluded, persisted intervals, including one spanning midnight.
	start := time.Date(2026, 12, 10, 23, 59, 0, 0, time.UTC).UnixMilli()
	_, err = db.Exec(`INSERT INTO `+prefix+`play_sessions VALUES('fixture-a',1,'fixture-launch',1,1,?,?,?,'job_empty',0),
		('fixture-b',2,'fixture-launch',1,1,?,?,?,'interrupted',0);
		INSERT INTO `+prefix+`play_spans VALUES('fixture-a',1,?,120000),('fixture-b',1,?,1000);`,
		start, start+120000, start+120000, start+300000, start+301000, start+301000, start, start+300000)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveAppearance(t.Context(), db, storage.Appearance{Blur: 85, Brightness: 55, Motion: "off"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func create(t *testing.T, f fixture, overwrite bool) Result {
	t.Helper()
	dst, err := f.s.ProbeDestination(f.zip)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.s.Create(t.Context(), f.db, dst, overwrite)
	if err != nil || r.Path != f.zip || r.Warning != "" {
		t.Fatalf("backup = %+v, %v", r, err)
	}
	return r
}

func preview(t *testing.T, f fixture) *Stage {
	t.Helper()
	s, err := f.s.Preview(t.Context(), f.zip)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func modify(t *testing.T, f fixture) {
	t.Helper()
	lib := library.New(f.db, f.s.Root)
	if err := lib.Delete(t.Context(), "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Update(t.Context(), "1", library.WorkInput{Title: "恢复前", Progress: "on_hold"}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Create(t.Context(), library.WorkInput{Title: "只在当前库"}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveAppearance(t.Context(), f.db, storage.DefaultAppearance()); err != nil {
		t.Fatal(err)
	}
}

func title(t *testing.T, dir string) string {
	t.Helper()
	db, err := storage.OpenReadOnly(filepath.Join(dir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var title string
	if err := db.QueryRow("SELECT title FROM " + prefix + "works WHERE id=1").Scan(&title); err != nil {
		t.Fatal(err)
	}
	return title
}

func TestBackupRoundTrip(t *testing.T) {
	f := newFixture(t)
	lib := library.New(f.db, f.s.Root)
	before, err := lib.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	coverDir := filepath.Join(f.s.Root, "covers")
	orphan := strings.Repeat("a", 32) + "-" + strings.Repeat("b", 64) + ".png"
	if err := os.WriteFile(filepath.Join(coverDir, orphan), []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
	create(t, f, false)
	s := preview(t, f)
	m := s.Manifest
	if m.Works != 2 || m.Sessions != 2 || m.Covers != 2 || m.Backgrounds != 2 || m.Resources != 4 {
		t.Fatalf("manifest %+v", m)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "covers", orphan)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("included orphan")
	}
	modify(t, f)
	r, err := f.s.Restore(t.Context(), f.db, s)
	if err != nil || r.RollbackPath == "" || r.Warning != "" {
		t.Fatal(r, err)
	}
	active, err := ActiveDirectory(t.Context(), f.s.Root)
	if err != nil || active == f.s.Root {
		t.Fatal(active, err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	restored := library.New(db, active)
	after, err := restored.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(before, after, func(a, b library.WorkSummary) bool {
		return backupJSON(a) == backupJSON(b)
	}) {
		t.Fatalf("works did not round trip: %+v", after)
	}
	profile, err := restored.Profile(t.Context(), 2026, time.UTC, time.Now())
	if err != nil || profile.SettledMs != 121000 || profile.ActiveDays != 2 {
		t.Fatal(profile, err)
	}
	if _, err := restored.Get(t.Context(), "3"); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatal("restore merged instead of replacing", err)
	}
	p, err := storage.ReadAppearance(t.Context(), db)
	if err != nil || p.Blur != 85 || p.Brightness != 55 || p.Motion != "off" {
		t.Fatal(p, err)
	}
	rollback, err := f.s.Preview(t.Context(), r.RollbackPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Close()
	if title(t, rollback.dir) != "恢复前" || title(t, f.s.Root) != "恢复前" {
		t.Fatal("lost old library")
	}
	for path, want := range f.external {
		data, err := os.ReadFile(path)
		if err != nil || sha256.Sum256(data) != want {
			t.Fatalf("external file %s changed: %v", path, err)
		}
	}
}

func backupJSON(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func TestFailuresLeavePriorLibraryAndZIP(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	old, err := os.ReadFile(f.zip)
	if err != nil {
		t.Fatal(err)
	}
	modify(t, f)
	die := errors.New("injected failure")
	for _, point := range []string{"snapshot", "write-archive", "publish-backup", "extract", "validate-schema", "rollback-snapshot", "generation-installed", "reopen", "before-commit"} {
		t.Run(point, func(t *testing.T) {
			s := preview(t, f)
			store := f.s
			store.fault = func(at string) error {
				if at == point {
					return die
				}
				return nil
			}
			var err error
			switch point {
			case "snapshot", "write-archive", "publish-backup":
				dst, probeErr := store.ProbeDestination(f.zip)
				if probeErr != nil {
					t.Fatal(probeErr)
				}
				_, err = store.Create(t.Context(), f.db, dst, true)
			case "extract", "validate-schema":
				_, err = store.Preview(t.Context(), f.zip)
			default:
				_, err = store.Restore(t.Context(), f.db, s)
			}
			if !errors.Is(err, die) {
				t.Fatalf("expected fault, got %v", err)
			}
			active, err := ActiveDirectory(t.Context(), f.s.Root)
			if err != nil || active != f.s.Root || title(t, active) != "恢复前" {
				t.Fatal(active, err)
			}
			now, err := os.ReadFile(f.zip)
			if err != nil || !bytes.Equal(now, old) {
				t.Fatal("previous destination changed", err)
			}
		})
	}
	store := f.s
	store.fault = func(at string) error {
		if at == "after-commit" {
			return die
		}
		return nil
	}
	r, err := store.Restore(t.Context(), f.db, preview(t, f))
	if err != nil || r.RollbackPath == "" || r.Warning == "" {
		t.Fatal(r, err)
	}
	if _, err := f.s.Preview(t.Context(), r.RollbackPath); err != nil {
		t.Fatal("rollback unavailable", err)
	}
}

func TestMaintenanceRejectsOccupiedAndTamperedStage(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	stage := preview(t, f)
	if _, err := f.db.Exec(`INSERT INTO ` + prefix + `launches(work_id,token,phase,owner_pid,owner_created)
		VALUES(1,'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','blocked',1,1)`); err != nil {
		t.Fatal(err)
	}
	dst, err := f.s.ProbeDestination(filepath.Join(t.TempDir(), "new.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Create(t.Context(), f.db, dst, false); !errors.Is(err, ErrRunning) {
		t.Fatal(err)
	}
	if _, err := f.s.Restore(t.Context(), f.db, stage); !errors.Is(err, ErrRunning) {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("DELETE FROM " + prefix + "launches; UPDATE " + prefix + "play_sessions SET closed_at_utc_ms=NULL,end_reason=NULL WHERE id='fixture-a'"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Create(t.Context(), f.db, dst, false); !errors.Is(err, ErrRunning) {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("UPDATE " + prefix + "play_sessions SET closed_at_utc_ms=last_confirmed_at_utc_ms,end_reason='job_empty' WHERE id='fixture-a'"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage.dir, DatabaseName+"-wal"), []byte("unverified"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Restore(t.Context(), f.db, stage); err == nil {
		t.Fatal("accepted unverified staging file")
	}
	if title(t, f.s.Root) != "灯台へ" {
		t.Fatal("current library changed")
	}
}

type zipItem struct {
	name string
	data []byte
	mode os.FileMode
}

func readZIP(t *testing.T, path string) []zipItem {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var items []zipItem
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, zipItem{entry.Name, data, entry.Mode()})
	}
	return items
}

func writeZIP(t *testing.T, path string, items []zipItem) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, item := range items {
		h := zip.FileHeader{Name: item.name, Method: zip.Deflate}
		h.SetMode(item.mode)
		w, err := z.CreateHeader(&h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
}

func patchDB(t *testing.T, items []zipItem, query string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), DatabaseName)
	if err := os.WriteFile(path, items[0].data, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(query)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	items[0].data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	refreshHash(t, items, 0)
}

func refreshHash(t *testing.T, items []zipItem, index int) {
	t.Helper()
	last := len(items) - 1
	var m Manifest
	if err := json.Unmarshal(items[last].data, &m); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(items[index].data)
	m.Files[index].Bytes = int64(len(items[index].data))
	m.Files[index].SHA256 = hex.EncodeToString(hash[:])
	items[last].data = []byte(backupJSON(m))
}

func TestRejectInvalidArchivesBeforeInstallation(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	good := readZIP(t, f.zip)
	changes := map[string]func(*testing.T, []zipItem) []zipItem{
		"missing manifest": func(_ *testing.T, x []zipItem) []zipItem { return x[:len(x)-1] },
		"bad manifest":     func(_ *testing.T, x []zipItem) []zipItem { x[len(x)-1].data = []byte("{}"); return x },
		"duplicate manifest key": func(_ *testing.T, x []zipItem) []zipItem {
			x[len(x)-1].data = append([]byte(`{"works":2,`), x[len(x)-1].data[1:]...)
			return x
		},
		"future format": func(_ *testing.T, x []zipItem) []zipItem {
			x[len(x)-1].data = bytes.Replace(x[len(x)-1].data, []byte(`"formatVersion":1`), []byte(`"formatVersion":2`), 1)
			return x
		},
		"future manifest schema": func(_ *testing.T, x []zipItem) []zipItem {
			x[len(x)-1].data = bytes.Replace(x[len(x)-1].data, []byte(fmt.Sprintf(`"schemaVersion":%d`, storage.SchemaVersion())), []byte(`"schemaVersion":99`), 1)
			return x
		},
		"missing resource": func(_ *testing.T, x []zipItem) []zipItem { return append(x[:1:1], x[2:]...) },
		"hash mismatch": func(_ *testing.T, x []zipItem) []zipItem {
			x[1].data = bytes.Repeat([]byte{7}, len(x[1].data))
			return x
		},
		"invalid image": func(t *testing.T, x []zipItem) []zipItem {
			x[1].data = []byte("not an image")
			refreshHash(t, x, 1)
			return x
		},
		"bad database": func(t *testing.T, x []zipItem) []zipItem {
			x[0].data = []byte("not SQLite")
			refreshHash(t, x, 0)
			return x
		},
		"foreign key": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, "PRAGMA foreign_keys=OFF; UPDATE "+prefix+"launch_configs SET work_id=987 WHERE work_id=1")
			return x
		},
		"wrong schema":  func(t *testing.T, x []zipItem) []zipItem { patchDB(t, x, "DROP INDEX works_cover_ref"); return x },
		"future schema": func(t *testing.T, x []zipItem) []zipItem { patchDB(t, x, "PRAGMA user_version=99"); return x },
		"business constraints": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, "UPDATE "+prefix+"works SET title=char(9) WHERE id=1")
			return x
		},
		"unsafe reference": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, "UPDATE "+prefix+"works SET cover_ref='../outside.png' WHERE id=1")
			return x
		},
		"changed check": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, `PRAGMA writable_schema=ON;
				UPDATE sqlite_schema SET sql=replace(sql,'blur BETWEEN 0 AND 100','blur BETWEEN 0 AND 105')
				WHERE name='`+prefix+`appearance_preferences';
				PRAGMA writable_schema=OFF;`)
			return x
		},
		"changed index": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, "DROP INDEX play_sessions_history; CREATE INDEX play_sessions_history ON "+prefix+"play_sessions(work_id, started_at_utc_ms ASC)")
			return x
		},
		"extra trigger": func(t *testing.T, x []zipItem) []zipItem {
			patchDB(t, x, "CREATE TRIGGER extras AFTER INSERT ON "+prefix+"works BEGIN SELECT 1; END")
			return x
		},
		"path traversal":         func(_ *testing.T, x []zipItem) []zipItem { x[1].name = "../outside.png"; return x },
		"Windows device and ADS": func(_ *testing.T, x []zipItem) []zipItem { x[1].name = "covers/CON.png:alt"; return x },
		"UNC path":               func(_ *testing.T, x []zipItem) []zipItem { x[1].name = `\\host\share\x`; return x },
		"absolute drive":         func(_ *testing.T, x []zipItem) []zipItem { x[1].name = "C:/outside.png"; return x },
		"symlink":                func(_ *testing.T, x []zipItem) []zipItem { x[1].mode = os.ModeSymlink | 0777; return x },
		"duplicate":              func(_ *testing.T, x []zipItem) []zipItem { return append(x, x[1]) },
		"case collision": func(_ *testing.T, x []zipItem) []zipItem {
			y := x[1]
			y.name = strings.ToUpper(y.name)
			return append(x, y)
		},
		"oversized expanded file": func(_ *testing.T, x []zipItem) []zipItem { x[1].data = make([]byte, library.MaxCoverBytes+1); return x },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "damaged.zip")
			writeZIP(t, target, change(t, slices.Clone(good)))
			if _, err := f.s.Preview(t.Context(), target); err == nil {
				t.Fatal("invalid ZIP accepted")
			}
			if title(t, f.s.Root) != "灯台へ" {
				t.Fatal("original data changed")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "broken.zip")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Preview(t.Context(), path); err == nil {
		t.Fatal("damaged ZIP accepted")
	}
	if _, _, err := transfer(t.Context(), io.Discard, strings.NewReader("abcd"), 3); err == nil {
		t.Fatal("stream allowed bytes beyond header size")
	}
}

func TestLeaseAndRestoreCrashInSeparateProcesses(t *testing.T) {
	f := newFixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	start := func(mode, root, archive string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestBackupProcessHelper$")
		cmd.Env = append(os.Environ(), "SHIONARI_BACKUP_HELPER="+mode, "SHIONARI_BACKUP_ROOT="+root, "SHIONARI_BACKUP_ZIP="+archive)
		return cmd
	}
	t.Run("separate instance holds database", func(t *testing.T) {
		first := start("lease", f.s.Root, f.zip)
		pipe, err := first.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := first.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { first.Process.Kill(); first.Wait() }()
		var ready [1]byte
		if _, err := io.ReadFull(pipe, ready[:]); err != nil || ready[0] != 'L' {
			t.Fatal(ready, err)
		}
		l, err := OpenLease(f.s.Root)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		if _, err := l.Exclusive(); !errors.Is(err, ErrBusy) {
			t.Fatal("maintenance admitted with another process", err)
		}
		if output, err := start("try-maintenance", f.s.Root, f.zip).CombinedOutput(); err != nil || !bytes.Contains(output, []byte("maintenance refused")) {
			t.Fatalf("second process did not refuse maintenance: %s %v", output, err)
		}
	})
	t.Run("forced-exit-during-backup", func(t *testing.T) {
		f := newFixture(t)
		create(t, f, false)
		old, err := os.ReadFile(f.zip)
		if err != nil {
			t.Fatal(err)
		}
		modify(t, f)
		child := start("write-archive", f.s.Root, f.zip)
		pipe, err := child.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if child.ProcessState == nil {
				_ = child.Process.Kill()
				_ = child.Wait()
			}
		}()
		var ready [1]byte
		if _, err := io.ReadFull(pipe, ready[:]); err != nil || ready[0] != 'C' {
			t.Fatalf("child did not start writing the ZIP: %q %v", ready[:], err)
		}
		if err := child.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err := child.Wait(); err == nil {
			t.Fatal("expected forced exit")
		}
		lease, err := OpenLease(f.s.Root)
		if err != nil {
			t.Fatal(err)
		}
		defer lease.Close()
		active, err := lease.ResolveActive(t.Context(), f.s.Root)
		if err != nil || active != f.s.Root || title(t, active) != "恢复前" {
			t.Fatal("original library unavailable after interrupted backup", err)
		}
		if got, err := os.ReadFile(f.zip); err != nil || !bytes.Equal(got, old) {
			t.Fatal("previous ZIP was changed", err)
		}
		_ = preview(t, f)
		release, err := lease.Exclusive()
		if err != nil {
			t.Fatal(err)
		}
		defer release(false)
		create(t, f, true)
		if got := title(t, preview(t, f).dir); got != "恢复前" {
			t.Fatalf("retry backed up wrong library: %q", got)
		}
	})
	for _, scenario := range []struct {
		name, step, want string
		legacy           bool
	}{
		{"generation-installed", "generation-installed", "恢复前", false},
		{"before-commit", "before-commit", "恢复前", false},
		{"after-commit-from-v7", "after-commit", "海岸 v7", true},
		{"after-commit-from-v8", "after-commit", "灯台へ", false},
	} {
		t.Run("forced-exit-"+scenario.name, func(t *testing.T) {
			f := newFixture(t)
			archive := f.zip
			if scenario.legacy {
				archive = legacyBackup(t)
			} else {
				create(t, f, false)
			}
			modify(t, f)
			cmd := start(scenario.step, f.s.Root, archive)
			pipe, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			var ready [1]byte
			if _, err := io.ReadFull(pipe, ready[:]); err != nil || ready[0] != 'C' {
				t.Fatalf("child did not reach %s: %q %v", scenario.step, ready[:], err)
			}
			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err == nil {
				t.Fatal("expected forced exit")
			}
			l, err := OpenLease(f.s.Root)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			dir, err := l.ResolveActive(t.Context(), f.s.Root)
			if err != nil {
				t.Fatal(err)
			}
			if title(t, dir) != scenario.want {
				t.Fatalf("unexpected active library: %s", dir)
			}
			rollbacks, err := os.ReadDir(filepath.Join(f.s.Root, rollbacksDir))
			if err != nil || len(rollbacks) < 1 {
				t.Fatal(rollbacks, err)
			}
			verified, err := f.s.Preview(t.Context(), filepath.Join(f.s.Root, rollbacksDir, rollbacks[0].Name()))
			if err != nil {
				t.Fatal(err)
			}
			defer verified.Close()
			if title(t, verified.dir) != "恢复前" {
				t.Fatal("invalid retained rollback")
			}
		})
	}
}

func TestBackupProcessHelper(t *testing.T) {
	mode := os.Getenv("SHIONARI_BACKUP_HELPER")
	if mode == "" {
		return
	}
	root := os.Getenv("SHIONARI_BACKUP_ROOT")
	lease, err := OpenLease(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	active, err := lease.ResolveActive(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if mode == "lease" {
		os.Stdout.Write([]byte("L"))
		time.Sleep(30 * time.Second)
		return
	}
	if mode == "try-maintenance" {
		if _, err := lease.Exclusive(); !errors.Is(err, ErrBusy) {
			t.Fatal("maintenance admitted with another process", err)
		}
		os.Stdout.WriteString("maintenance refused\n")
		return
	}
	if _, err := lease.Exclusive(); err != nil {
		t.Fatal(err)
	}
	s := Store{Root: root, Active: active, Version: "0.1.0-dev", fault: func(at string) error {
		if at == mode {
			os.Stdout.Write([]byte("C"))
			time.Sleep(30 * time.Second)
		}
		return nil
	}}
	if mode == "write-archive" {
		dst, err := s.ProbeDestination(os.Getenv("SHIONARI_BACKUP_ZIP"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.Create(t.Context(), db, dst, true)
		t.Fatal("did not exit at backup write point", err)
	}
	stage, err := s.Preview(t.Context(), os.Getenv("SHIONARI_BACKUP_ZIP"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(t.Context(), db, stage); err != nil {
		t.Fatal(err)
	}
	t.Fatal("did not reach crash point")
}

func TestDamagedPublishedGenerationNeverOpensAnEmptyLibrary(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	modify(t, f)
	result, err := f.s.Restore(t.Context(), f.db, preview(t, f))
	if err != nil {
		t.Fatal(err)
	}
	marker, err := os.ReadFile(filepath.Join(f.s.Root, pointerName))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.s.Root, generations, strings.TrimSpace(string(marker)))
	if err := os.Remove(filepath.Join(dir, DatabaseName)); err != nil {
		t.Fatal(err)
	}
	if path, err := ActiveDirectory(t.Context(), f.s.Root); err == nil || path != "" {
		t.Fatalf("startup accepted missing active database: %q %v", path, err)
	}
	checkpoint, err := f.s.Preview(t.Context(), result.RollbackPath)
	if err != nil {
		t.Fatal(err)
	}
	defer checkpoint.Close()
	if title(t, checkpoint.dir) != "恢复前" || title(t, f.s.Root) != "恢复前" {
		t.Fatal("prior library or rollback was lost")
	}
}

func TestMissingPointerAfterVerifiedRestoreDoesNotOpenOldLibrary(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	modify(t, f)
	if _, err := f.s.Restore(t.Context(), f.db, preview(t, f)); err != nil {
		t.Fatal(err)
	}
	active, err := ActiveDirectory(t.Context(), f.s.Root)
	if err != nil {
		t.Fatal(err)
	}
	if got := title(t, active); got != "灯台へ" {
		t.Fatalf("restored title = %q", got)
	}

	if err := os.Remove(filepath.Join(f.s.Root, pointerName)); err != nil {
		t.Fatal(err)
	}
	if path, err := ActiveDirectory(t.Context(), f.s.Root); err == nil || path != "" {
		t.Fatalf("startup accepted a missing pointer with an already verified generation: old library selected = %v, error = %v", path == f.s.Root, err)
	}
	if title(t, active) != "灯台へ" || title(t, f.s.Root) != "恢复前" {
		t.Fatal("active or previous library was changed")
	}
}

func TestEmptyBackupAndOrdinaryFileFailures(t *testing.T) {
	root := t.TempDir()
	external, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), filepath.Join(root, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f := fixture{s: Store{Root: root, Active: root, Version: "0.1.0-dev"}, db: db, zip: filepath.Join(external, "empty.zip")}
	create(t, f, false)
	empty := preview(t, f)
	if m := empty.Manifest; m.Works != 0 || m.Sessions != 0 || m.Resources != 0 {
		t.Fatalf("non-empty manifest for new library: %+v", m)
	}
	if _, err := f.s.Preview(t.Context(), filepath.Join(external, "missing.zip")); err == nil {
		t.Fatal("missing archive passed preview")
	}
	// A regular file in place of the staging directory is a deterministic
	// filesystem failure even when the test runner has elevated permissions.
	other := t.TempDir()
	blocker := filepath.Join(other, stagingDir)
	if err := os.WriteFile(blocker, []byte("synthetic blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	otherStore := Store{Root: other, Active: other, Version: f.s.Version}
	if _, err := otherStore.Preview(t.Context(), f.zip); err == nil {
		t.Fatal("preview reported success with no usable staging directory")
	}
	target := filepath.Join(external, "slot")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	dst, err := f.s.ProbeDestination(filepath.Join(target, "empty.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("target directory vanished"), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := f.s.Create(t.Context(), db, dst, false); err == nil || result.Path != "" {
		t.Fatal("missing target directory reported a successful backup")
	}
	keep, err := ActiveDirectory(t.Context(), root)
	if err != nil || keep != root {
		t.Fatal("file operation changed active library", err)
	}
	if _, err := f.s.Restore(t.Context(), db, empty); err != nil {
		t.Fatal(err)
	}
	active, err := ActiveDirectory(t.Context(), root)
	if err != nil || active == root {
		t.Fatal("empty restore did not publish a new generation", err)
	}
	restored, err := storage.Open(t.Context(), filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	f.s.Active, f.db, f.zip = active, restored, filepath.Join(external, "second.zip")
	create(t, f, false)
	if _, err := f.s.Restore(t.Context(), restored, preview(t, f)); err != nil {
		t.Fatal(err)
	}
	again, err := ActiveDirectory(t.Context(), root)
	if err != nil || again == root || again == active {
		t.Fatal("second restore did not publish a distinct generation", err)
	}
}
