package main

import (
	"database/sql"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	_ "modernc.org/sqlite"
)

type Record struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

type Snapshot struct {
	Platform string   `json:"platform"`
	Path     string   `json:"path"`
	Records  []Record `json:"records"`
}

type inputError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e inputError) Error() string { return e.Message }

type ProbeService struct {
	db     *sql.DB
	path   string
	app    *application.App
	window application.Window
}

func openStore(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS probe (id INTEGER PRIMARY KEY, text TEXT NOT NULL)")
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *ProbeService) Save(text string) (Record, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Record{}, inputError{Code: "EMPTY_TEXT", Message: "Test text is required"}
	}
	result, err := s.db.Exec("INSERT INTO probe (text) VALUES (?)", text)
	if err != nil {
		return Record{}, err
	}
	id, err := result.LastInsertId()
	return Record{ID: id, Text: text}, err
}

func (s *ProbeService) Read() (Snapshot, error) {
	data := Snapshot{Platform: runtime.GOOS + "/" + runtime.GOARCH, Path: s.path, Records: []Record{}}
	rows, err := s.db.Query("SELECT id, text FROM probe ORDER BY id")
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var record Record
		if err := rows.Scan(&record.ID, &record.Text); err != nil {
			return Snapshot{}, err
		}
		data.Records = append(data.Records, record)
	}
	return data, rows.Err()
}

func (s *ProbeService) Emit() {
	s.app.Event.Emit(eventName, "GO_EVENT_OK")
}

type FileSelection struct {
	Path      string `json:"path"`
	Cancelled bool   `json:"cancelled"`
}

func (s *ProbeService) PickFile() (FileSelection, error) {
	path, err := s.app.Dialog.OpenFile().AttachToWindow(s.window).PromptForSingleSelection()
	if err != nil {
		return FileSelection{}, err
	}
	return FileSelection{Path: path, Cancelled: path == ""}, nil
}
