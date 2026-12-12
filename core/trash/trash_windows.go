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
	foDelete           = 0x3
	fofSilent          = 0x4
	fofNoConfirmation  = 0x10
	fofAllowUndo       = 0x40
	fofNoErrorUI       = 0x400
	fofWantNukeWarning = 0x4000
)

// SHQUERYRBINFO (natural alignment on 64-bit).
type shQueryRBInfo struct {
	CbSize   uint32
	Size     int64
	NumItems int64
}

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

var (
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperationW   = shell32.NewProc("SHFileOperationW")
	procSHQueryRecycleBinW = shell32.NewProc("SHQueryRecycleBinW")
)

// checkRecycleBin refuses volumes without a Recycle Bin, where
// SHFileOperationW would delete permanently.
func checkRecycleBin(abs string) error {
	root := windowsVolumeRoot(abs)
	if root == "" {
		return fmt.Errorf("trash: cannot determine the volume of %s: %w", abs, ErrUnsupported)
	}
	r16, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	info := shQueryRBInfo{CbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	hr, _, _ := procSHQueryRecycleBinW.Call(uintptr(unsafe.Pointer(r16)), uintptr(unsafe.Pointer(&info)))
	if hr != 0 {
		return fmt.Errorf("no Recycle Bin on volume %s (0x%x): %w", root, hr, ErrUnsupported)
	}
	return nil
}

func MoveToTrash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	if err := checkRecycleBin(abs); err != nil {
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
		Flags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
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
