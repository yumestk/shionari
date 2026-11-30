package exe

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestHintsPreserveWindowsText(t *testing.T) {
	for path, want := range map[string]string{
		`C:\作品\潮鳴り\game.exe`:                "潮鳴り",
		`C:\games\同じ海.exe`:                  "同じ海",
		`C:\games\START.EXE`:                "",
		`C:\launcher.exe`:                   "",
		`\\server\share\白い_物語\launcher.exe`: "白い 物語",
	} {
		hints, err := Inspect(path, "darwin")
		if err != nil || hints.Path != path || hints.Query != want {
			t.Fatalf("%q = %+v, %v; want %q", path, hints, err, want)
		}
	}
	if SamePath(`C:\a\Game.exe`, `c:\a\game.exe`, "darwin") {
		t.Fatal("macOS should not infer Windows file identity")
	}
}

func TestPEHeaderReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "起動 ゲーム.exe")
	b := make([]byte, 90)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[60:], 64)
	copy(b[64:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[84:], 2)
	binary.LittleEndian.PutUint16(b[86:], 2)
	binary.LittleEndian.PutUint16(b[88:], 0x20b)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkPE(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(b) {
		t.Fatalf("changed fixture: %v", err)
	}
	binary.LittleEndian.PutUint16(b[86:], 0x2000)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkPE(path); err == nil {
		t.Fatal("DLL accepted as an EXE")
	}
	if err := checkPE(path + ".missing"); err == nil {
		t.Fatal("missing file accepted")
	}
}
