// A disposable Wails host. The launch, clock, transactions and lease are Shionari's.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/launch"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	root := os.Getenv("SHIONARI_DATA_DIR")
	dir := filepath.Dir(root)
	if !filepath.IsAbs(root) || filepath.Base(root) != "isolated" || len(os.Args) != 2 {
		return fmt.Errorf("launch with the lab driver")
	}
	if _, err := os.Stat(filepath.Join(dir, "w23.synthetic")); err != nil {
		return err
	}
	lease, err := backup.OpenLease(root)
	if err != nil {
		return err
	}
	defer lease.Close()
	active, err := lease.ResolveActive(ctx, root)
	if err != nil {
		return err
	}
	db, err := storage.Open(ctx, filepath.Join(active, backup.DatabaseName))
	if err != nil {
		return err
	}
	defer db.Close()
	lib := library.New(db, active)
	runner := launch.New(lib, nil)
	defer runner.Close()
	mode := os.Args[1]
	if mode != "resume" {
		exe := filepath.Join(dir, "合成 作品", "entry.exe")
		work, err := lib.Create(ctx, library.WorkInput{Title: "W23", Progress: "unplayed", LaunchPath: &exe})
		if err != nil {
			return err
		}
		if err = runner.Start(ctx, work.ID); err != nil {
			return err
		}
	}
	app := application.New(application.Options{Name: "W23"})
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "W23", Width: 480, Height: 320, HTML: "<h1>W23</h1>"})
	var exiting atomic.Bool
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if mode == "background" && !exiting.Load() {
			e.Cancel()
			w.Hide()
		}
	})
	go func() {
		// File gates stand in for explicit menu commands on a non-input desktop.
		for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
			if os.Remove(filepath.Join(dir, "show")) == nil {
				w.Show()
			}
			if os.Remove(filepath.Join(dir, "quit")) == nil {
				break
			}
		}
		exiting.Store(true)
		w.Close()
	}()
	return app.Run()
}
