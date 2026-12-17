package storage

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestSchemaSQLLineEndings(t *testing.T) {
	if want := os.Getenv("SHIONARI_TEST_SQL_SHA256"); want != "" {
		got := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(migrations, ""))))
		if got != want {
			t.Fatalf("embedded migrations %s, expected %s", got, want)
		}
	}

	for _, tc := range []struct {
		name, a, b string
		equal      bool
	}{
		{"mixed", "CREATE TABLE t(\na,\r\nb)", "CREATE TABLE t(\r\na,\nb)", true},
		{"quoted LF unchanged", "SELECT\n'a\nb'", "SELECT\r\n'a\nb'", true},
		{"comments", "-- ' \n/* ' \n */\nSELECT 1", "-- ' \r\n/* ' \r\n */\r\nSELECT 1", true},
		{"literal", "DEFAULT 'a''b\nc'", "DEFAULT 'a''b\r\nc'", false},
		{"double quote", "\"a\"\"b\nc\"", "\"a\"\"b\r\nc\"", false},
		{"backtick", "`a``b\nc`", "`a``b\r\nc`", false},
		{"bracket", "[a\nb]", "[a\r\nb]", false},
		{"quoted comment", "'--/*\n*/'", "'--/*\r\n*/'", false},
		{"after comment", "/* ' */ DEFAULT 'a\nb'", "/* ' */ DEFAULT 'a\r\nb'", false},
		{"bare CR", "a\rb", "a\nb", false},
		{"extra CR", "a\r\r\nb", "a\r\nb", false},
		{"space", "a\nb", "a b", false},
		{"extra newline", "a\n", "a", false},
		{"constraint", "CHECK(\nx>0)", "CHECK(\r\nx>=0)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if sameSchemaSQL(tc.a, tc.b) != tc.equal || sameSchemaSQL(tc.b, tc.a) != tc.equal {
				t.Fatalf("expected equality %t for %q and %q in both directions", tc.equal, tc.a, tc.b)
			}
		})
	}
}
