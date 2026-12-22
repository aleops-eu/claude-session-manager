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
	return strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(s)
}

// shCdTarget extracts the quoted directory from "cd -- <q> && ..." and has sh
// print it back.
func shCdTarget(t *testing.T, sh string) string {
	t.Helper()
	if !strings.HasPrefix(sh, "cd -- ") {
		t.Fatalf("sh: %q", sh)
	}
	q := strings.TrimPrefix(sh, "cd -- ")
	q = q[:strings.LastIndex(q, " && ")]
	out, err := exec.Command("sh", "-c", "printf %s "+q).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestTerminalCommand_DarwinQuotesPath(t *testing.T) {
	dirs := []string{
		`/Users/a/мой "проект" 's`,
		"/tmp/we\\ird $(x) `y`\nz",
		"-dash",
	}
	for _, dir := range dirs {
		c, err := TerminalCommand("darwin", dir, sid, "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		args := c.Args
		if c.Name != "osascript" || len(args) != 4 || args[0] != "-e" || args[2] != "-e" {
			t.Fatalf("shape: %s %q", c.Name, args)
		}
		if args[3] != `tell application "Terminal" to activate` {
			t.Fatalf("activate: %q", args[3])
		}
		const pre = `tell application "Terminal" to do script "`
		if !strings.HasPrefix(args[1], pre) || !strings.HasSuffix(args[1], `"`) {
			t.Fatalf("script: %q", args[1])
		}
		sh := unescapeAppleScript(strings.TrimSuffix(strings.TrimPrefix(args[1], pre), `"`))
		if !strings.HasSuffix(sh, " && claude --resume "+sid) {
			t.Fatalf("sh tail: %q", sh)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		if got := shCdTarget(t, sh); got != dir {
			t.Fatalf("round-trip: got %q want %q", got, dir)
		}
	}
}

func TestTerminalCommand_WindowsPrefersWT(t *testing.T) {
	c, err := TerminalCommand("windows", `C:\a b`, sid, "", "", found("wt.exe"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-d", `C:\a b`, "cmd.exe", "/k", "claude", "--resume", sid}
	if c.Name != "wt.exe" || !reflect.DeepEqual(c.Args, want) || c.Dir != `C:\a b` {
		t.Fatalf("got %+v", c)
	}
}

func TestTerminalCommand_WindowsFallbackCmd(t *testing.T) {
	dir := `C:\R&D %X%`
	c, err := TerminalCommand("windows", dir, sid, "", "", found())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/c", "start", "", "cmd.exe", "/k", "claude", "--resume", sid}
	if c.Name != "cmd.exe" || !reflect.DeepEqual(c.Args, want) || c.Dir != dir {
		t.Fatalf("got %+v", c)
	}
	for _, a := range c.Args {
		if strings.Contains(a, dir) {
			t.Fatalf("dir leaked into args: %q", a)
		}
	}
}

func TestTerminalCommand_LinuxFirstFound(t *testing.T) {
	c, err := TerminalCommand("linux", "/home/a/it's", sid, "", "", found("konsole", "xterm"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-e", "sh", "-c", `cd -- '/home/a/it'\''s' && exec claude --resume ` + sid}
	if c.Name != "konsole" || !reflect.DeepEqual(c.Args, want) {
		t.Fatalf("got %+v", c)
	}
	c, _ = TerminalCommand("linux", "/d", sid, "", "", found("gnome-terminal", "xterm"))
	if c.Name != "gnome-terminal" || c.Args[0] != "--" || c.Args[1] != "sh" {
		t.Fatalf("gnome: %+v", c)
	}
	c, _ = TerminalCommand("linux", "/d", sid, "", "", found("x-terminal-emulator", "gnome-terminal"))
	if c.Name != "x-terminal-emulator" {
		t.Fatalf("order: %s", c.Name)
	}
	c, _ = TerminalCommand("linux", "-dash", sid, "", "", found("xterm"))
	if runtime.GOOS != "windows" {
		if got := shCdTarget(t, c.Args[3]); got != "-dash" {
			t.Fatalf("dash dir: %q", got)
		}
	}
}

func TestTerminalCommand_LinuxNoneFound(t *testing.T) {
	_, err := TerminalCommand("linux", "/d", sid, "", "", found())
	if err == nil || err.Error() != "no terminal emulator found; set one in Settings" {
		t.Fatalf("err = %v", err)
	}
}

func TestTerminalCommand_LinuxProgramNameTemplate(t *testing.T) {
	c, err := TerminalCommand("linux", "/d x", sid, "alacritty", "", found())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-e", "sh", "-c", `cd -- '/d x' && exec claude --resume ` + sid}
	if c.Name != "alacritty" || !reflect.DeepEqual(c.Args, want) {
		t.Fatalf("got %+v", c)
	}
	c, _ = TerminalCommand("linux", "/d", sid, "gnome-terminal", "", found())
	if c.Name != "gnome-terminal" || c.Args[0] != "--" {
		t.Fatalf("gnome template: %+v", c)
	}
}

func TestTerminalCommand_BlankTemplateUsesDefault(t *testing.T) {
	c, err := TerminalCommand("linux", "/d", sid, "  \t ", "", found("xterm"))
	if err != nil || c.Name != "xterm" {
		t.Fatalf("got %+v %v", c, err)
	}
}

func TestTerminalCommand_Template(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		c, err := TerminalCommand(goos, "/p q", sid, `kitty --directory {dir} {cmd}`, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"--directory", "/p q", "claude", "--resume", sid}
		if c.Name != "kitty" || !reflect.DeepEqual(c.Args, want) {
			t.Fatalf("%s: got %+v", goos, c)
		}
	}
	c, err := TerminalCommand("linux", "/p", sid, `"my term" --title 'a b' {cmd}`, "", nil)
	if err != nil || c.Name != "my term" || !reflect.DeepEqual(c.Args, []string{"--title", "a b", "claude", "--resume", sid}) {
		t.Fatalf("quotes: %+v %v", c, err)
	}
	if _, err := TerminalCommand("linux", "/p", sid, `"unterminated {cmd}`, "", nil); err == nil {
		t.Fatal("want error for unterminated quote")
	}
}

func TestTerminalCommand_TemplateSinglePass(t *testing.T) {
	c, err := TerminalCommand("linux", "/x/{cmd}/y", sid, `t --d={dir} --c={cmd}`, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--d=/x/{cmd}/y", "--c=claude --resume " + sid}
	if !reflect.DeepEqual(c.Args, want) {
		t.Fatalf("got %q", c.Args)
	}
}

func TestRevealCommand(t *testing.T) {
	cases := []struct {
		goos, path string
		want       Command
	}{
		{"darwin", "/a/b", Command{Name: "open", Args: []string{"-R", "/a/b"}}},
		{"windows", `C:\a\b`, Command{Name: "explorer.exe", Args: []string{`/select,C:\a\b`}}},
		{"linux", "/a/b", Command{Name: "xdg-open", Args: []string{"/a"}}},
	}
	for _, c := range cases {
		if got := RevealCommand(c.goos, c.path); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v", c.goos, got)
		}
	}
}

func TestExplorerCmdLine(t *testing.T) {
	c := RevealCommand("windows", `C:\a b\c.jsonl`)
	if got, want := explorerCmdLine(c), `explorer.exe /select,"C:\a b\c.jsonl"`; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := explorerCmdLine(RevealCommand("darwin", "/a")); got != "" {
		t.Fatalf("non-explorer: %q", got)
	}
}

func TestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	if err := Run(Command{Name: "true", Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if err := Run(Command{Name: "/nonexistent/prog"}); err == nil {
		t.Fatal("want error")
	}
}

func TestTerminalCommand_WindowsTerminalEscapesSemicolon(t *testing.T) {
	c, err := TerminalCommand("windows", `C:\a;b`, sid, "", "", found("wt.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Args[1] != `C:\a\;b` {
		t.Fatalf("dir arg = %q", c.Args[1])
	}
	if c.Dir != `C:\a;b` {
		t.Fatalf("Dir must stay unescaped, got %q", c.Dir)
	}
}

func TestTerminalCommand_RejectsNonUUIDSessionID(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		for _, bad := range []string{"", "abc", "x; rm -rf /", sid + "&calc"} {
			if _, err := TerminalCommand(goos, "/p", bad, "", "", found("wt.exe", "xterm")); err == nil {
				t.Errorf("%s accepted session id %q", goos, bad)
			}
		}
	}
}

func TestTerminalCommand_ConfigDir(t *testing.T) {
	t.Run("darwin", func(t *testing.T) {
		c, err := TerminalCommand("darwin", "/p", sid, "", `/p/it's dir`, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(unescapeAppleScript(c.Args[1]), `CLAUDE_CONFIG_DIR='/p/it'\''s dir' claude --resume`) {
			t.Fatalf("arg: %q", c.Args[1])
		}
	})
	t.Run("darwin quotes", func(t *testing.T) {
		c, _ := TerminalCommand("darwin", "/p", sid, "", `/a"b;c`, nil)
		if !strings.Contains(unescapeAppleScript(c.Args[1]), `CLAUDE_CONFIG_DIR='/a"b;c' claude`) {
			t.Fatalf("arg: %q", c.Args[1])
		}
	})
	t.Run("linux", func(t *testing.T) {
		c, err := TerminalCommand("linux", "/d", sid, "", "/c", found("xterm"))
		if err != nil {
			t.Fatal(err)
		}
		script := c.Args[len(c.Args)-1]
		if !strings.HasSuffix(script, "exec env CLAUDE_CONFIG_DIR='/c' claude --resume '"+sid+"'") && !strings.HasSuffix(script, "exec env CLAUDE_CONFIG_DIR=/c claude --resume "+sid) {
			t.Fatalf("script: %q", script)
		}
	})
	t.Run("windows skips wt", func(t *testing.T) {
		c, err := TerminalCommand("windows", `C:\a`, sid, "", `C:\c d`, found("wt.exe"))
		if err != nil {
			t.Fatal(err)
		}
		if c.Name != "cmd.exe" || !reflect.DeepEqual(c.Env, []string{`CLAUDE_CONFIG_DIR=C:\c d`}) {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("windows no config keeps wt", func(t *testing.T) {
		c, _ := TerminalCommand("windows", `C:\a`, sid, "", "", found("wt.exe"))
		if c.Name != "wt.exe" || c.Env != nil {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("template", func(t *testing.T) {
		c, err := TerminalCommand("linux", "/p", sid, `kitty {cmd}`, "/c", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(c.Env, []string{"CLAUDE_CONFIG_DIR=/c"}) {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("empty config has no variable", func(t *testing.T) {
		for _, goos := range []string{"darwin", "linux", "windows"} {
			c, err := TerminalCommand(goos, "/p", sid, "", "", found("xterm"))
			if err != nil {
				t.Fatal(err)
			}
			if c.Env != nil || strings.Contains(strings.Join(c.Args, " "), "CLAUDE_CONFIG_DIR") {
				t.Fatalf("%s: %+v", goos, c)
			}
		}
	})
}

func TestTerminalCommand_TemplateCarriesConfigDir(t *testing.T) {
	const dir = `/c/it's a dir`
	t.Run("whole word", func(t *testing.T) {
		for _, goos := range []string{"darwin", "linux"} {
			c, err := TerminalCommand(goos, "/p", sid, `kitty {cmd}`, dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"env", "CLAUDE_CONFIG_DIR=" + dir, "claude", "--resume", sid}
			if c.Name != "kitty" || !reflect.DeepEqual(c.Args, want) {
				t.Fatalf("%s: args %q", goos, c.Args)
			}
			if !reflect.DeepEqual(c.Env, []string{"CLAUDE_CONFIG_DIR=" + dir}) {
				t.Fatalf("%s: env %q", goos, c.Env)
			}
		}
	})
	t.Run("substring", func(t *testing.T) {
		c, err := TerminalCommand("linux", "/p", sid, `term --cmd={cmd}`, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		arg := strings.TrimPrefix(c.Args[0], "--cmd=")
		// The joined form must survive a shell round trip word for word.
		out, err := exec.Command("sh", "-c", `for w in `+arg+`; do printf '%s\n' "$w"; done`).Output()
		if err != nil {
			t.Fatal(err)
		}
		want := "env\nCLAUDE_CONFIG_DIR=" + dir + "\nclaude\n--resume\n" + sid + "\n"
		if string(out) != want {
			t.Fatalf("arg %q -> %q", arg, out)
		}
	})
	t.Run("windows keeps env only", func(t *testing.T) {
		c, err := TerminalCommand("windows", `C:\p`, sid, `wt {cmd}`, `C:\c d`, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(c.Args, []string{"claude", "--resume", sid}) || !reflect.DeepEqual(c.Env, []string{`CLAUDE_CONFIG_DIR=C:\c d`}) {
			t.Fatalf("%+v", c)
		}
	})
}

func TestTerminalCommandRemote_AddsFlagEverywhere(t *testing.T) {
	const want = "--remote-control"
	has := func(c Command) bool {
		return strings.Contains(strings.Join(append([]string{c.Name}, c.Args...), " "), want)
	}
	cases := []struct {
		goos, tmpl string
		look       func(string) (string, error)
	}{
		{"darwin", "", nil},
		{"windows", "", found("wt.exe")},
		{"windows", "", found()},
		{"linux", "", found("xterm")},
		{"linux", "alacritty", found()},
		{"linux", "kitty {cmd}", nil},
	}
	for _, tc := range cases {
		c, err := TerminalCommandRemote(tc.goos, "/p", sid, tc.tmpl, "", tc.look)
		if err != nil || !has(c) {
			t.Errorf("%s %q: %+v %v", tc.goos, tc.tmpl, c, err)
		}
		plain, _ := TerminalCommand(tc.goos, "/p", sid, tc.tmpl, "", tc.look)
		if has(plain) {
			t.Errorf("%s %q: plain open carries the flag", tc.goos, tc.tmpl)
		}
	}
	c, _ := TerminalCommandRemote("linux", "/p", sid, "kitty {cmd}", "/c", nil)
	if !has(c) || !strings.Contains(strings.Join(c.Args, " "), "CLAUDE_CONFIG_DIR=/c") {
		t.Errorf("config dir template: %+v", c)
	}
}
