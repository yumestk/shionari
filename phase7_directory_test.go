package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPhase7DirectoryRequiresExplicitFixture(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".shionari-phase7-qa")
	for _, path := range []string{"", ".", root} {
		if _, err := phase7Directory(path); err == nil {
			t.Fatalf("accepted unmarked directory %q", path)
		}
	}
	for _, s := range []string{"wrong", "synthetic\r\n"} {
		if err := os.WriteFile(marker, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		dir, err := phase7Directory(root)
		if s == "wrong" && err == nil {
			t.Fatal("accepted wrong marker")
		}
		if s != "wrong" && (err != nil || dir != root) {
			t.Fatal(dir, err)
		}
	}
}
