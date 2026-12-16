package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Dialogs exposes native dialogs to the frontend. Wails v2 offers directory
// pickers only through the Go runtime, so they are bound as a service.
type Dialogs struct {
	ctx context.Context
}

// ChooseDirectory shows the native folder picker and returns the chosen
// path, or "" if the user cancelled.
func (d *Dialogs) ChooseDirectory(title string) (string, error) {
	return runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: title})
}
