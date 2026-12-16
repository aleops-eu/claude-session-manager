package launch

import (
	"errors"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const sid = "11111111-2222-3333-4444-555555555555"

func found(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, f := range names {
			if f == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

func unescapeAppleScript(s string) string {
	r := strings.NewReplacer(`\\`, `\`, `\"`, `"`)
	return r.Replace(s)
}

func TestTerminalCommand_DarwinQuotesPath(t *testing.T) {
	dir := `/Users/a/мой "проект" 's`
	name, args, err := TerminalCommand("darwin", dir, sid, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if name != "osascript" || len(args) != 4 || args[0] != "-e" || args[2] != "-e" {
		t.Fatalf("shape: %s %q", name, args)
	}
	if args[3] != `tell application "Terminal" to activate` {
		t.Fatalf("activate: %q", args[3])
	}
	const pre = `tell application "Terminal" to do script "`
	if !strings.HasPrefix(args[1], pre) || !strings.HasSuffix(args[1], `"`) {
		t.Fatalf("script: %q", args[1])
	}
	sh := unescapeAppleScript(strings.TrimSuffix(strings.TrimPrefix(args[1], pre), `"`))
	if !strings.HasSuffix(sh, " && claude --resume "+shQuote(sid)) && !strings.HasSuffix(sh, " && claude --resume "+sid) {
		t.Fatalf("sh tail: %q", sh)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// Prove the quoting round-trips: have sh print the cd target.
	cdPart := strings.TrimSuffix(strings.TrimPrefix(sh, "cd "), sh[strings.Index(sh, " && claude"):])
	out, err := exec.Command("sh", "-c", "printf %s "+cdPart).Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != dir {
		t.Fatalf("round-trip: got %q want %q", out, dir)
	}
}

func TestTerminalCommand_WindowsPrefersWT(t *testing.T) {
	name, args, err := TerminalCommand("windows", `C:\a b`, sid, "", found("wt.exe"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-d", `C:\a b`, "claude", "--resume", sid}
	if name != "wt.exe" || !reflect.DeepEqual(args, want) {
		t.Fatalf("got %s %q", name, args)
	}
}

func TestTerminalCommand_WindowsFallbackCmd(t *testing.T) {
	name, args, err := TerminalCommand("windows", `C:\a b`, sid, "", found())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/c", "start", "", "/d", `C:\a b`, "cmd.exe", "/k", "claude", "--resume", sid}
	if name != "cmd.exe" || !reflect.DeepEqual(args, want) {
		t.Fatalf("got %s %q", name, args)
	}
}

func TestTerminalCommand_LinuxFirstFound(t *testing.T) {
	dir := "/home/a/it's"
	name, args, err := TerminalCommand("linux", dir, sid, "", found("konsole", "xterm"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-e", "sh", "-c", `cd '/home/a/it'\''s' && exec claude --resume ` + sid}
	if name != "konsole" || !reflect.DeepEqual(args, want) {
		t.Fatalf("got %s %q", name, args)
	}
	name, args, _ = TerminalCommand("linux", "/d", sid, "", found("gnome-terminal", "xterm"))
	if name != "gnome-terminal" || args[0] != "--" || args[1] != "sh" {
		t.Fatalf("gnome: %s %q", name, args)
	}
	name, _, _ = TerminalCommand("linux", "/d", sid, "", found("x-terminal-emulator", "gnome-terminal"))
	if name != "x-terminal-emulator" {
		t.Fatalf("order: %s", name)
	}
}

func TestTerminalCommand_LinuxNoneFound(t *testing.T) {
	_, _, err := TerminalCommand("linux", "/d", sid, "", found())
	if err == nil || err.Error() != "no terminal emulator found; set one in Settings" {
		t.Fatalf("err = %v", err)
	}
}

func TestTerminalCommand_LinuxProgramNameTemplate(t *testing.T) {
	name, args, err := TerminalCommand("linux", "/d x", sid, "alacritty", found())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-e", "sh", "-c", `cd '/d x' && exec claude --resume ` + sid}
	if name != "alacritty" || !reflect.DeepEqual(args, want) {
		t.Fatalf("got %s %q", name, args)
	}
	name, args, _ = TerminalCommand("linux", "/d", sid, "gnome-terminal", found())
	if name != "gnome-terminal" || args[0] != "--" {
		t.Fatalf("gnome template: %s %q", name, args)
	}
}

func TestTerminalCommand_Template(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		name, args, err := TerminalCommand(goos, "/p q", sid, `kitty --directory {dir} {cmd}`, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"--directory", "/p q", "claude", "--resume", sid}
		if name != "kitty" || !reflect.DeepEqual(args, want) {
			t.Fatalf("%s: got %s %q", goos, name, args)
		}
	}
	name, args, err := TerminalCommand("linux", "/p", sid, `"my term" --title 'a b' {cmd}`, nil)
	if err != nil || name != "my term" || !reflect.DeepEqual(args, []string{"--title", "a b", "claude", "--resume", sid}) {
		t.Fatalf("quotes: %s %q %v", name, args, err)
	}
	if _, _, err := TerminalCommand("linux", "/p", sid, `"unterminated {cmd}`, nil); err == nil {
		t.Fatal("want error for unterminated quote")
	}
}

func TestRevealCommand(t *testing.T) {
	cases := []struct {
		goos, path, name string
		args             []string
	}{
		{"darwin", "/a/b", "open", []string{"-R", "/a/b"}},
		{"windows", `C:\a\b`, "explorer.exe", []string{`/select,C:\a\b`}},
		{"linux", "/a/b", "xdg-open", []string{"/a"}},
	}
	for _, c := range cases {
		n, a := RevealCommand(c.goos, c.path)
		if n != c.name || !reflect.DeepEqual(a, c.args) {
			t.Errorf("%s: got %s %q", c.goos, n, a)
		}
	}
}

func TestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	if err := Run("true", nil); err != nil {
		t.Fatal(err)
	}
	if err := Run("/nonexistent/prog", nil); err == nil {
		t.Fatal("want error")
	}
}
