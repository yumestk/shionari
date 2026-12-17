//go:build windows

// launch-fixture is a synthetic game tree that exits through a directory-local gate.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type marker struct {
	PID       int
	Group     int
	Parent    int
	Depth     int
	Arch      string
	Directory string
	Image     string
}

func run() error {
	data, err := os.ReadFile("fixture.json")
	if err != nil {
		return err
	}
	var config struct {
		Depth         int
		Seconds       int
		VisibleWindow bool
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return err
	}
	if config.Depth < 0 || config.Depth > 3 || config.Seconds < 5 || config.Seconds > 300 {
		return fmt.Errorf("fixture depth must be 0–3 and timeout 5–300 seconds")
	}
	if config.VisibleWindow {
		if runtime.GOARCH != "amd64" || config.Depth != 0 || len(os.Args) != 1 {
			return fmt.Errorf("VisibleWindow requires a direct x64 entry at depth 0")
		}
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		hwnd, err := createWindow()
		if err != nil {
			return err
		}
		defer destroyWindow.Call(hwnd)
	}
	group, depth, parent := os.Getpid(), config.Depth, 0
	if len(os.Args) != 1 {
		if len(os.Args) != 4 {
			return fmt.Errorf("expected group, depth, parent")
		}
		group, err = strconv.Atoi(os.Args[1])
		if err != nil || group < 1 {
			return fmt.Errorf("invalid group")
		}
		depth, err = strconv.Atoi(os.Args[2])
		if err != nil || depth < 0 || depth > 2 {
			return fmt.Errorf("invalid depth")
		}
		parent, err = strconv.Atoi(os.Args[3])
		if err != nil || parent < 1 {
			return fmt.Errorf("invalid parent")
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	image, err := os.Executable()
	if err != nil {
		return err
	}
	record, err := json.Marshal(marker{os.Getpid(), group, parent, depth, runtime.GOARCH, dir, image})
	if err != nil {
		return err
	}
	path := fmt.Sprintf("started-%d-%d.json", group, depth)
	if err := os.WriteFile(path, record, 0600); err != nil {
		return err
	}
	if depth > 0 {
		child := exec.Command(image, strconv.Itoa(group), strconv.Itoa(depth-1), strconv.Itoa(os.Getpid()))
		if err := child.Start(); err != nil {
			return err
		}
		return child.Process.Release()
	}
	deadline := time.Now().Add(time.Duration(config.Seconds) * time.Second)
	for time.Now().Before(deadline) {
		if config.VisibleWindow {
			pollWindow()
		}
		if _, err := os.Stat(fmt.Sprintf("release-%d", group)); err == nil {
			return os.WriteFile(fmt.Sprintf("exited-%d", group), nil, 0600)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}
