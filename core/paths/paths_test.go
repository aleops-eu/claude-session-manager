package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncodeProjectDir(t *testing.T) {
	cases := map[string]string{
		"/Users/a/git/claude-session-manager": "-Users-a-git-claude-session-manager",
		"/var/folders/6m/p0g_n8/T":            "-var-folders-6m-p0g-n8-T",
		`C:\Users\a\my proj`:                  "C--Users-a-my-proj",
		"/p/😀":                                "-p---",
		"/p/ü":                                "-p--",
	}
	for in, want := range cases {
		got, err := EncodeProjectDir(in)
		if err != nil || got != want {
			t.Errorf("EncodeProjectDir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := EncodeProjectDir(strings.Repeat("a", 200)); err != nil {
		t.Errorf("200 chars must be ok: %v", err)
	}
	if _, err := EncodeProjectDir(strings.Repeat("a", 199) + "😀"); !errors.Is(err, ErrPathTooLong) {
		t.Errorf("astral char counts as 2 units: %v", err)
	}
	if _, err := EncodeProjectDir(strings.Repeat("a", 201)); !errors.Is(err, ErrPathTooLong) {
		t.Errorf("want ErrPathTooLong, got %v", err)
	}
}

func TestIsUnder(t *testing.T) {
	cases := []struct {
		child, parent string
		want          bool
	}{
		{"/a/foo", "/a/foo", true},
		{"/a/foo/bar", "/a/foo", true},
		{"/a/foobar", "/a/foo", false},
		{"/a/f o/ü", "/a/f o", true},
	}
	for _, c := range cases {
		if got := IsUnder(c.child, c.parent); got != c.want {
			t.Errorf("IsUnder(%q,%q)=%v want %v", c.child, c.parent, got, c.want)
		}
	}
}

func TestDetect(t *testing.T) {
	x := filepath.Join(t.TempDir(), "x")
	t.Setenv("CLAUDE_CONFIG_DIR", x)
	c, err := Detect()
	if err != nil || c.ConfigDir != x || c.GlobalJSON != filepath.Join(x, ".claude.json") {
		t.Fatalf("env: %+v %v", c, err)
	}
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	c, err = Detect()
	if err != nil || c.ConfigDir != filepath.Join(home, ".claude") || c.GlobalJSON != filepath.Join(home, ".claude.json") {
		t.Fatalf("home: %+v %v", c, err)
	}
	if c.ProjectsDir() != filepath.Join(home, ".claude", "projects") {
		t.Errorf("ProjectsDir=%s", c.ProjectsDir())
	}
}

func TestIsUnderPure(t *testing.T) {
	cases := []struct {
		child, parent string
		sep           byte
		fold, want    bool
	}{
		{`c:\users\a\b`, `C:\Users\A`, '\\', true, true},
		{`C:\foobar`, `C:\foo`, '\\', true, false},
		{`C:/Users/a/b`, `C:\Users\a`, '\\', true, true},
		{`C:\foo\x`, `C:\`, '\\', true, true},
		{"/a/foo/bar", "/a/foo/", '/', false, true},
		{"/a/foo", "/", '/', false, true},
		{"/a/foo/../bar", "/a/foo", '/', false, false},
		{"/a/foo/bar/..", "/a/foo", '/', false, true},
		{"/a/foo/../foo/x", "/a/foo", '/', false, true},
		{"/a/Foo/bar", "/a/foo", '/', false, false},
		{"/a/foo", "/a/foo/bar", '/', false, false},
	}
	for _, c := range cases {
		if got := isUnder(c.child, c.parent, c.sep, c.fold); got != c.want {
			t.Errorf("isUnder(%q,%q,%q,%v)=%v want %v", c.child, c.parent, c.sep, c.fold, got, c.want)
		}
	}
}

func TestDetectWith_OverrideWins(t *testing.T) {
	env := t.TempDir()
	over := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", env)
	c, err := DetectWith(over)
	if err != nil || c.ConfigDir != over || c.GlobalJSON != filepath.Join(over, ".claude.json") {
		t.Fatalf("got %+v, %v", c, err)
	}
	c, err = DetectWith("")
	if err != nil || c.ConfigDir != env {
		t.Fatalf("empty override: %+v, %v", c, err)
	}
}

func TestDetectWith_Explicit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if c, err := DetectWith(filepath.Join(home, "x")); err != nil || !c.Explicit {
		t.Fatalf("override: %+v %v", c, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "env"))
	if c, err := DetectWith(""); err != nil || !c.Explicit {
		t.Fatalf("env: %+v %v", c, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if c, err := DetectWith(""); err != nil || c.Explicit {
		t.Fatalf("neither: %+v %v", c, err)
	}
}

func TestDetectWith_OverrideIsDefaultFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	def := filepath.Join(home, ".claude")
	if err := os.MkdirAll(def, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	forms := []string{def, def + string(filepath.Separator)}
	if err := os.Symlink(def, link); err == nil {
		forms = append(forms, link)
	}
	for _, f := range forms {
		c, err := DetectWith(f)
		if err != nil || c.Explicit || c.ConfigDir != def || c.GlobalJSON != filepath.Join(home, ".claude.json") {
			t.Errorf("DetectWith(%q) = %+v, %v; want default config", f, c, err)
		}
	}
	// An env var pointing at ~/.claude is honoured as-is.
	t.Setenv("CLAUDE_CONFIG_DIR", def)
	if c, _ := DetectWith(""); !c.Explicit || c.GlobalJSON != filepath.Join(def, ".claude.json") {
		t.Errorf("env ~/.claude must stay explicit: %+v", c)
	}
}
