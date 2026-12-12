//go:build perflab

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/yumestk/shionari/internal/library"
)

//go:embed lab/performance.js
var labJS []byte

var labLog *os.File

func labPrepare() error {
	dir, output := os.Getenv("SHIONARI_DATA_DIR"), os.Getenv("SHIONARI_PERF_LOG")
	if !filepath.IsAbs(dir) || !filepath.IsAbs(output) {
		return fmt.Errorf("perflab requires absolute isolated data and log paths")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), ".shionari-perflab-root")); err != nil {
		return fmt.Errorf("perflab requires an isolated parent directory: %w", err)
	}
	var err error
	labLog, err = os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	return err
}

func labRecord(fields map[string]any) {
	fields["epoch_ms"] = float64(time.Now().UnixMicro()) / 1000
	_ = json.NewEncoder(labLog).Encode(fields)
}

func labMark(name string) { labRecord(map[string]any{"event": name}) }

func labWindow(window *application.WebviewWindow) {
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { labMark("window-show-event") })
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		labMark("wails-runtime-ready")
		// A bare CLI-launched test binary can miss the platform show event.
		time.AfterFunc(250*time.Millisecond, func() {
			application.InvokeAsync(func() {
				if !window.IsVisible() {
					labMark("harness-show-fallback")
					window.Show()
				}
				labMark("harness-focus")
				window.SetAlwaysOnTop(true)
				window.Focus()
			})
		})
	})
}

func labAssets(middleware func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		next = middleware(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/", "/index.html":
				if r.Method == http.MethodGet {
					index, err := assets.ReadFile("frontend/dist/index.html")
					if err != nil {
						http.Error(w, "lab read index", 500)
						return
					}
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					index = []byte(strings.Replace(string(index), "<head>", "<head><script src=\"/__perflab.js\"></script>", 1))
					_, _ = w.Write(index)
					return
				}
			case "/__perflab.js":
				w.Header().Set("Content-Type", "text/javascript")
				_, _ = w.Write(labJS)
				return
			case "/__perflab-config":
				_ = json.NewEncoder(w).Encode(map[string]string{
					"scenario": os.Getenv("SHIONARI_PERF_SCENARIO"), "fixture": os.Getenv("SHIONARI_PERF_FIXTURE_MODE"),
					"works": os.Getenv("SHIONARI_PERF_WORKS"), "soakSeconds": os.Getenv("SHIONARI_PERF_SOAK"),
				})
				return
			case "/__perflab-evidence":
				if r.Method != http.MethodPost {
					http.Error(w, "POST required", 405)
					return
				}
				var data map[string]any
				if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&data); err != nil || data == nil {
					http.Error(w, "invalid sample", 400)
					return
				}
				if data["event"] == "resource-sample" {
					var mem runtime.MemStats
					runtime.ReadMemStats(&mem)
					data["go_heap_alloc"] = mem.HeapAlloc
					data["go_heap_inuse"] = mem.HeapInuse
					data["go_gc"] = mem.NumGC
					data["go_gc_pause_ns_total"] = mem.PauseTotalNs
				}
				labRecord(data)
				w.WriteHeader(http.StatusNoContent)
				if data["event"] == "done" || data["event"] == "fatal" {
					time.AfterFunc(time.Second, application.Get().Quit)
				}
				return
			}
			if strings.HasPrefix(r.URL.Path, library.CoverPrefix) {
				begin := time.Now()
				next.ServeHTTP(w, r)
				labRecord(map[string]any{"event": "cover-request", "ms": float64(time.Since(begin).Microseconds()) / 1000})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
