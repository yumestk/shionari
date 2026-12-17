package storage

import (
	"context"
	"database/sql"
	"errors"
)

type Appearance struct {
	Blur       int    `json:"blur"`
	Brightness int    `json:"brightness"`
	Motion     string `json:"motion"`
}

func DefaultAppearance() Appearance {
	return Appearance{Blur: 50, Brightness: 70, Motion: "system"}
}

var ErrInvalidAppearance = errors.New("invalid appearance preferences")

func (p Appearance) valid() bool {
	return validPercent(p.Blur, 0) && validPercent(p.Brightness, 20) && validMotion(p.Motion)
}

func validPercent(n, minimum int) bool {
	return n >= minimum && n <= 100 && n%5 == 0
}

func validMotion(mode string) bool {
	return mode == "system" || mode == "on" || mode == "off"
}

func ReadAppearance(ctx context.Context, db *sql.DB) (Appearance, error) {
	p := DefaultAppearance()
	var blur, brightness sql.NullInt64
	var motion sql.NullString
	err := db.QueryRowContext(ctx, "SELECT blur, brightness, motion FROM "+TablePrefix+"appearance_preferences WHERE id=1").
		Scan(&blur, &brightness, &motion)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if blur.Valid && blur.Int64 >= 0 && blur.Int64 <= 100 && validPercent(int(blur.Int64), 0) {
		p.Blur = int(blur.Int64)
	}
	if brightness.Valid && brightness.Int64 >= 20 && brightness.Int64 <= 100 && validPercent(int(brightness.Int64), 20) {
		p.Brightness = int(brightness.Int64)
	}
	if motion.Valid && validMotion(motion.String) {
		p.Motion = motion.String
	}
	return p, nil
}

func SaveAppearance(ctx context.Context, db *sql.DB, p Appearance) error {
	if !p.valid() {
		return ErrInvalidAppearance
	}
	_, err := db.ExecContext(ctx, `INSERT INTO `+TablePrefix+`appearance_preferences (id, blur, brightness, motion)
		VALUES (1, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET blur=excluded.blur,
		brightness=excluded.brightness, motion=excluded.motion`, p.Blur, p.Brightness, p.Motion)
	return err
}
