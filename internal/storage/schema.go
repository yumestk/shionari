package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// MatchesCurrentSchema checks SQL definitions before using any application table
// in an untrusted database. In particular, extra triggers and views are rejected.
func MatchesCurrentSchema(ctx context.Context, db *sql.DB) error {
	expectedDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer expectedDB.Close()
	if err := migrate(ctx, expectedDB); err != nil {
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
	if !slices.Equal(actual, expected) {
		return fmt.Errorf("备份数据库的表、索引或约束与 Shionari 不一致。")
	}
	return nil
}

func schemaObjects(ctx context.Context, db *sql.DB) ([][4]string, error) {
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
