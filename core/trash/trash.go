// Package trash moves paths to the OS trash. It never deletes permanently and
// never falls back to os.RemoveAll.
package trash

import "errors"

var ErrUnsupported = errors.New("trash: unsupported platform")
