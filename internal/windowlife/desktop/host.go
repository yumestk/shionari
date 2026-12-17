package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari/internal/launch"
	"github.com/yumestk/shionari/internal/windowlife"
)

type Host interface {
	Configure(*application.Options)
	Start(*application.App, *application.WebviewWindow, *launch.Service, func() bool)
	SetMaintenance(windowlife.Maintenance) bool
	Finish(string, bool)
	SkipSave(string)
	RequestQuit()
	Close()
}
