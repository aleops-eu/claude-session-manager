// Package appname is the single source of the product name.
package appname

import (
	"os"
	"path/filepath"
)

// Name is the product name.
const Name = "csm"

// ToolDir returns the tool's own config directory: os.UserConfigDir()/csm.
func ToolDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, Name), nil
}
