package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/internal/appname"
	"github.com/alexleyn/csm/internal/uiapi"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is set at release build time with -ldflags "-X main.version=<v>".
var version = "dev"

func main() {
	toolDir, err := appname.ToolDir()
	if err != nil {
		log.Fatal(err)
	}
	svc, err := uiapi.New(toolDir, launch.Run)
	if err != nil {
		log.Fatal(err)
	}
	dialogs := &Dialogs{}
	updater := newUpdater(toolDir, version)

	err = wails.Run(&options.App{
		Title:     "csm — sessions for Claude Code",
		Width:     1280,
		Height:    800,
		MinWidth:  900,
		MinHeight: 560,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: func(ctx context.Context) {
			dialogs.ctx = ctx
			updater.ctx = ctx
		},
		Bind: []interface{}{svc, dialogs, updater},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "csm",
				Message: "Session manager for Claude Code\n© ALeOps",
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
