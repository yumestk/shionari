package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// MatchesSchema checks SQL definitions before using any application table
// in an untrusted database. In particular, extra triggers and views are rejected.
func MatchesSchema(ctx context.Context, db *sql.DB, version int) error {
	return matchesSchema(ctx, db, version)
}

type schemaReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func matchesSchema(ctx context.Context, db schemaReader, version int) error {
	if version < 1 || version > SchemaVersion() {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	expectedDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer expectedDB.Close()
	if err := migrate(ctx, expectedDB, version); err != nil {
		return err
	}
	expected, err := schemaObjects(ctx, expectedDB)
	if err != nil {
		return err
	}
	actual, err := schemaObjects(ctx, db)
	if err != nil {
		return err
	}
	if !slices.EqualFunc(actual, expected, func(a, e [4]string) bool {
		return slices.Equal(a[:3], e[:3]) && sameSchemaSQL(a[3], e[3])
	}) {
		return fmt.Errorf("备份数据库的表、索引或约束与 Shionari 不一致。")
	}
	return nil
}

func schemaObjects(ctx context.Context, db schemaReader) ([][4]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT type,name,tbl_name,coalesce(sql,'') FROM sqlite_schema ORDER BY type,name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var definitions [][4]string
	for rows.Next() {
		var object [4]string
		if err := rows.Scan(&object[0], &object[1], &object[2], &object[3]); err != nil {
			return nil, err
		}
		definitions = append(definitions, object)
	}
	return definitions, rows.Err()
}

// Follow the trusted definition. Only line endings outside SQLite strings and
// quoted identifiers may differ. Doubled delimiters close and reopen the quote.
func sameSchemaSQL(actual, expected string) bool {
	if actual == expected {
		return true
	}
	var quote byte
	var lineComment, blockComment bool
	for expected != "" {
		if quote == 0 {
			if strings.HasPrefix(expected, "\r\n") {
				expected = expected[1:]
			}
			if strings.HasPrefix(actual, "\r\n") {
				actual = actual[1:]
			}
		}

		n := 1
		switch {
		case quote != 0:
			if expected[0] == quote {
				quote = 0
			}
		case lineComment:
			lineComment = expected[0] != '\n'
		case blockComment:
			if strings.HasPrefix(expected, "*/") {
				blockComment, n = false, 2
			}
		case strings.HasPrefix(expected, "--"):
			lineComment = true
		case strings.HasPrefix(expected, "/*"):
			blockComment, n = true, 2
		default:
			switch expected[0] {
			case '\'', '"', '`':
				quote = expected[0]
			case '[':
				quote = ']'
			}
		}
		if !strings.HasPrefix(actual, expected[:n]) {
			return false
		}
		actual, expected = actual[n:], expected[n:]
	}
	return actual == ""
}
