//go:build !perflab

package main

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func labPrepare() error                    { return nil }
func labMark(string)                       {}
func labWindow(*application.WebviewWindow) {}
func labAssets(middleware func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return middleware
}
