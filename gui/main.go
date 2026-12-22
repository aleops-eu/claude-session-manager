package main

import (
	"context"
	"embed"
	"log"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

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

	var appCtx context.Context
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
			appCtx = ctx
			dialogs.ctx = ctx
			updater.ctx = ctx
			uiapi.SetURLOpener(svc, func(u string) { wruntime.BrowserOpenURL(ctx, u) })
		},
		Menu: appMenu(func() context.Context { return appCtx }),
		Bind: []interface{}{svc, dialogs, updater},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "csm",
				Message: aboutText(),
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Events the menu sends to the frontend.
const (
	eventCheckUpdates = "menu:check-updates"
	eventSettings     = "menu:settings"
)

// appMenu is the macOS menu bar: the stock app menu has no room for our own
// items, so the csm menu is built here. Other systems keep no menu bar.
func appMenu(ctx func() context.Context) *menu.Menu {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	m := menu.NewMenu()
	app := m.AddSubmenu("csm")
	app.AddText("About csm", nil, func(*menu.CallbackData) {
		_, _ = wruntime.MessageDialog(ctx(), wruntime.MessageDialogOptions{
			Type: wruntime.InfoDialog, Title: "csm", Message: aboutText(),
		})
	})
	app.AddText("Check for Updates…", nil, func(*menu.CallbackData) {
		wruntime.EventsEmit(ctx(), eventCheckUpdates)
	})
	app.AddSeparator()
	app.AddText("Settings…", keys.CmdOrCtrl(","), func(*menu.CallbackData) {
		wruntime.EventsEmit(ctx(), eventSettings)
	})
	app.AddSeparator()
	app.AddText("Hide csm", keys.CmdOrCtrl("h"), func(*menu.CallbackData) { wruntime.Hide(ctx()) })
	app.AddText("Quit csm", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { wruntime.Quit(ctx()) })
	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	return m
}

// aboutText is the About box body, led by the version.
func aboutText() string {
	return "Version " + version + "\nSession manager for Claude Code\n© ALeOps"
}
