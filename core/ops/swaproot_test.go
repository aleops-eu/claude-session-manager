package ops

import "testing"

func TestSwapRootWindowsStyles(t *testing.T) {
	if got := swapRoot(`C:/Users/a/old/sub`, `C:\Users\a\old`, `D:\new`); got != `D:/new/sub` {
		t.Errorf("forward: %q", got)
	}
	if got := swapRoot(`C:\Users\a\old\sub`, `C:/Users/a/old`, `D:/new`); got != `D:\new\sub` {
		t.Errorf("backslash: %q", got)
	}
}
