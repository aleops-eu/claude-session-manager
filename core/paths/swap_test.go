package paths

import (
	"runtime"
	"testing"
)

func TestSwapPrefixWindows(t *testing.T) {
	cases := []struct {
		p, old, new, want string
		ok                bool
	}{
		{`C:\Users\a\old`, `C:\Users\a\old`, `D:\work\new`, `D:\work\new`, true},
		{`C:\Users\a\old\sub`, `C:\Users\a\old`, `D:\work\new`, `D:\work\new\sub`, true},
		{`C:/Users/a/old`, `C:\Users\a\old`, `D:\work\new`, `D:/work/new`, true},
		{`C:/Users/a/old/sub`, `C:\Users\a\old`, `D:\work\new`, `D:/work/new/sub`, true},
		{`c:/users/A/old/sub`, `C:\Users\a\old`, `D:\work\new`, `D:/work/new/sub`, true},
		{`C:\Users\a\old\sub`, `C:/Users/a/old`, `D:/work/new`, `D:\work\new\sub`, true},
		{`C:\Users\a\oldX`, `C:\Users\a\old`, `D:\new`, `C:\Users\a\oldX`, false},
		{`C:\Users\a\other`, `C:\Users\a\old`, `D:\new`, `C:\Users\a\other`, false},
		{`C:\x\sub`, `C:\x`, `D:\`, `D:\sub`, true},
		{`C:\x`, `C:\x`, `D:\`, `D:\`, true},
	}
	for _, c := range cases {
		got, ok := SwapPrefix(c.p, c.old, c.new)
		if got != c.want || ok != c.ok {
			t.Errorf("SwapPrefix(%q, %q, %q) = %q, %v; want %q, %v", c.p, c.old, c.new, got, ok, c.want, c.ok)
		}
	}
}

func TestSwapPrefixUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	cases := []struct {
		p, old, new, want string
		ok                bool
	}{
		{"/p/acme", "/p/acme", "/q/acme", "/q/acme", true},
		{"/p/acme/admin", "/p/acme/", "/q/acme", "/q/acme/admin", true},
		{"/p/acmeX", "/p/acme", "/q", "/p/acmeX", false},
		{"/p/acme/a", "/p/acme", "/", "/a", true},
		{"/p/acme", "/p/acme", "/", "/", true},
		{"/a", "/", "/x", "/x/a", true},
		{`/p/a\b`, "/p", "/q", `/q/a\b`, true},
	}
	for _, c := range cases {
		got, ok := SwapPrefix(c.p, c.old, c.new)
		if got != c.want || ok != c.ok {
			t.Errorf("SwapPrefix(%q, %q, %q) = %q, %v; want %q, %v", c.p, c.old, c.new, got, ok, c.want, c.ok)
		}
	}
}

func TestLexicalKey(t *testing.T) {
	if LexicalKey(`C:\Users\a\Proj`) != LexicalKey(`c:/users/a/proj/`) {
		t.Error("windows keys must compare separator- and case-insensitively")
	}
	if runtime.GOOS == "linux" && LexicalKey("/a/B") == LexicalKey("/a/b") {
		t.Error("linux keys are case-sensitive")
	}
}
