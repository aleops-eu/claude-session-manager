//go:build windows && (amd64 || arm64)

package trash

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	foDelete          = 0x3
	fofSilent         = 0x4
	fofNoConfirmation = 0x10
	fofAllowUndo      = 0x40
	fofNoErrorUI      = 0x400
)

// SHFILEOPSTRUCTW (packed as on the platform's natural alignment).
type shFileOpStruct struct {
	Hwnd                 uintptr
	Func                 uint32
	From                 *uint16
	To                   *uint16
	Flags                uint16
	AnyOperationsAborted int32
	NameMappings         uintptr
	ProgressTitle        *uint16
}

var procSHFileOperationW = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

func MoveToTrash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	u, err := windows.UTF16FromString(abs)
	if err != nil {
		return err
	}
	u = append(u, 0) // double-NUL terminated
	op := shFileOpStruct{
		Func:  foDelete,
		From:  &u[0],
		Flags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return fmt.Errorf("trash: SHFileOperationW failed: 0x%x", r)
	}
	if op.AnyOperationsAborted != 0 {
		return fmt.Errorf("trash: operation aborted")
	}
	if _, err := os.Lstat(abs); err == nil {
		return fmt.Errorf("trash: %s still exists after trashing", abs)
	}
	return nil
}
