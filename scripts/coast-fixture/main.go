package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func record(ctx context.Context, lib *library.Library, index int, now time.Time) error {
	work, err := lib.Create(ctx, library.CoastSampleBook(index))
	if err != nil || work.Progress == "unplayed" {
		return err
	}

	daysAgo := 21 + index*5%3650
	sessions := 3 + index%6
	if index < library.CoastFeaturedCount {
		daysAgo = max(0, index-1)
		sessions = 10 + index%4
	}
	for visit := range sessions {
		input := library.ManualPlayInput{
			Date:    now.AddDate(0, 0, -daysAgo-visit*(2+index%5)).Format(time.DateOnly),
			Minutes: int64(18 + (63+index*89+visit*29)%117),
		}
		if err := lib.SaveManualPlay(ctx, work.ID, "", input, now); err != nil {
			return err
		}
	}

	var archive library.PersonalInput
	if work.Progress == "completed" {
		rating := 66 + index*13%35
		finished := now.AddDate(0, 0, -daysAgo).Format(time.DateOnly)
		archive.Rating, archive.CompletedDate = &rating, &finished
	}
	if index%4 == 0 {
		minutes := int64(335 + index%19*47)
		archive.HistoricalMinutes = &minutes
	}
	if archive.Rating != nil || archive.HistoricalMinutes != nil {
		_, err = lib.SavePersonal(ctx, work.ID, archive)
	}
	return err
}

func create(path, art string, count int) error {
	if storage.SchemaVersion() != 8 {
		return errors.New("此样本仅支持 v8 数据库")
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0700); err != nil {
		return fmt.Errorf("必须指定全新的目录：%w", err)
	}
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(root, "shionari.sqlite"))
	if err != nil {
		return err
	}
	lib := library.New(db, root)
	now := time.Now()
	for index := count - 1; index >= 0; index-- {
		if err := record(ctx, lib, index, now); err != nil {
			return errors.Join(fmt.Errorf("第 %d 部：%w", index+1, err), db.Close())
		}
	}
	if art != "" {
		works, err := lib.List(ctx)
		if err != nil {
			return errors.Join(err, db.Close())
		}
		for i, w := range works {
			for _, kind := range []string{"cover", "background"} {
				path := filepath.Join(art, fmt.Sprintf("%d-%s.png", i+1, kind))
				if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
					continue
				}
				if kind == "cover" {
					_, err = lib.SetCover(ctx, w.ID, path)
				} else {
					_, err = lib.SetBackground(ctx, w.ID, path)
				}
				if err != nil {
					return errors.Join(err, db.Close())
				}
			}
		}
	}
	return db.Close()
}

func main() {
	count := flag.Int("count", library.CoastSampleCount, "合成作品数量")
	art := flag.String("art", "", "可选插画目录，按 1-cover.png 和 1-background.png 命名")
	flag.Parse()
	if flag.NArg() != 1 || strings.TrimSpace(flag.Arg(0)) == "" || *count < 0 {
		log.Fatal("用法：go run ./scripts/coast-fixture [-count 360] <全新目录>")
	}
	if err := create(flag.Arg(0), *art, *count); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("v8 · %d 部作品 · %s\n", *count, flag.Arg(0))
}
