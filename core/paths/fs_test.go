package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDetectRelativeConfigDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("CLAUDE_CONFIG_DIR", "rel/.claude")
	c, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(c.ConfigDir) || !filepath.IsAbs(c.GlobalJSON) {
		t.Fatalf("not absolute: %+v", c)
	}
	if !strings.HasSuffix(c.ConfigDir, filepath.Join("rel", ".claude")) {
		t.Fatalf("ConfigDir = %q", c.ConfigDir)
	}
}

func TestIsUnderFSSymlink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real", "proj")
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(filepath.Join(base, "real"), link); err != nil {
		t.Skip("no symlinks")
	}
	if !IsUnderFS(filepath.Join(link, "proj", "sub"), real) {
		t.Error("symlinked child must be under the real parent")
	}
	if !IsUnderFS(filepath.Join(real, "sub", "missing", "deeper"), filepath.Join(link, "proj")) {
		t.Error("nonexistent child under real must be under the symlinked parent")
	}
	if IsUnderFS(filepath.Join(base, "real"), real) {
		t.Error("parent must not be under child")
	}
	if SamePathKey(link) != SamePathKey(filepath.Join(base, "real")) {
		t.Error("SamePathKey must resolve symlinks")
	}
}

func TestIsUnderFSCase(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case-insensitive platforms only")
	}
	base := t.TempDir()
	p := filepath.Join(base, "Proj")
	os.MkdirAll(p, 0o755)
	if !IsUnderFS(filepath.Join(base, "proj", "Sub"), p) {
		t.Error("case variant must be under")
	}
	if !IsUnderFS(filepath.Join(base, "PROJ"), p) {
		t.Error("case variant must be same")
	}
}
