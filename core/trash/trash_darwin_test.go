//go:build darwin

package trash

import "testing"

func TestCheckTrashableFSLocal(t *testing.T) {
	if err := checkTrashableFS(t.TempDir()); err != nil {
		t.Fatalf("local temp dir refused: %v", err)
	}
}
