//go:build darwin

package trash

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func MoveToTrash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	var out []byte
	if st, serr := os.Stat("/usr/bin/trash"); serr == nil && !st.IsDir() {
		out, err = exec.Command("/usr/bin/trash", abs).CombinedOutput()
	} else {
		esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(abs)
		script := `tell application "Finder" to delete POSIX file "` + esc + `"`
		out, err = exec.Command("osascript", "-e", script).CombinedOutput()
	}
	if err != nil {
		return fmt.Errorf("trash: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if _, err := os.Lstat(abs); err == nil {
		return fmt.Errorf("trash: %s still exists after trashing", abs)
	}
	return nil
}
