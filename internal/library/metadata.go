package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

type VNDBMetadata struct {
	ID            string   `json:"id"`
	OriginalTitle string   `json:"originalTitle"`
	Aliases       []string `json:"aliases"`
	Developers    []string `json:"developers"`
	Released      string   `json:"released"`
}

// AssociateVNDB updates only the selected metadata and text fields.
func (l *Library) AssociateVNDB(ctx context.Context, workID string, metadata VNDBMetadata, title, synopsis *string) (WorkSummary, error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	if title != nil {
		value := strings.TrimSpace(*title)
		if value == "" || invalidText(value) {
			return WorkSummary{}, InputError{Code: "INVALID_TITLE", Field: "title", Message: "请输入有效的作品名称。"}
		}
		title = &value
	}
	if synopsis != nil && invalidText(*synopsis) {
		return WorkSummary{}, InputError{Code: "INVALID_SYNOPSIS", Field: "synopsis", Message: "请输入有效的简介。"}
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()
	if err := setMetadata(ctx, tx, id, metadata, title, synopsis); err != nil {
		return WorkSummary{}, err
	}
	work, err := getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, tx.Commit()
}

func setMetadata(ctx context.Context, tx *sql.Tx, id int64, value VNDBMetadata, title, synopsis *string) error {
	aliases, err := json.Marshal(value.Aliases)
	if err != nil {
		return err
	}
	developers, err := json.Marshal(value.Developers)
	if err != nil {
		return err
	}
	return expectWork(tx.ExecContext(ctx, `
		UPDATE `+tablePrefix+`works SET vndb_id = ?, vndb_original_title = ?, vndb_aliases = ?, vndb_developers = ?,
			vndb_released = ?, title = COALESCE(?, title), synopsis = COALESCE(?, synopsis)
		WHERE id = ?`, value.ID, value.OriginalTitle, string(aliases), string(developers), value.Released, title, synopsis, id))
}
