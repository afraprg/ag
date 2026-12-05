package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testConfig = `
- name: greet
  description: say hello
  flags:
    - name: who
      description: who to greet
    - name: greeting
      optional: true
      default: hello
  cmds:
    - echo ${greeting} ${who}
- name: fail
  cmds:
    - exit 7
`

type result struct {
	code           int
	stdout, stderr string
}

// runAg runs the CLI in a temp dir containing testConfig (if non-empty).
func runAg(t *testing.T, cfg string, args ...string) result {
	t.Helper()
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	os.MkdirAll(home, 0o755)
	if cfg != "" {
		os.WriteFile(filepath.Join(dir, ".ag.yaml"), []byte(cfg), 0o644)
	}
	var stdout, stderr bytes.Buffer
	code := Main(args, Env{
		Stdin:   strings.NewReader(""),
		Stdout:  &stdout,
		Stderr:  &stderr,
		Environ: os.Environ(),
		Getenv:  func(string) string { return "" },
		Getwd:   func() (string, error) { return dir, nil },
		HomeDir: func() (string, error) { return home, nil },
		Version: "v1.2.3",
	})
	return result{code, stdout.String(), stderr.String()}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		args    []string
		want    map[string]string
		wantErr string
	}{
		{[]string{"--a=1", "--b", "2"}, map[string]string{"a": "1", "b": "2"}, ""},
		{[]string{"--q=a=b"}, map[string]string{"q": "a=b"}, ""},
		{[]string{"--e="}, map[string]string{"e": ""}, ""},
		{[]string{"--a"}, nil, "needs a value"},
		{[]string{"--a", "--b=1"}, nil, "needs a value"},
		{[]string{"x"}, nil, "unexpected argument"},
		{[]string{"--=1"}, nil, "invalid flag"},
		{[]string{"--a=1", "--a=2"}, nil, "more than once"},
	}
	for _, tt := range tests {
		inv, err := parseArgs(tt.args)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%v: got error %v, want %q", tt.args, err, tt.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(inv.values, tt.want) {
			t.Errorf("%v: got %v, %v", tt.args, inv.values, err)
		}
	}

	inv, _ := parseArgs([]string{"--dry-run", "-h"})
	if !inv.dryRun || !inv.help {
		t.Error("--dry-run / -h not recognised")
	}
}

func TestRun(t *testing.T) {
	r := runAg(t, testConfig, "greet", "--who=world")
	if r.code != 0 || r.stdout != "hello world\n" {
		t.Fatalf("got %+v", r)
	}
	r = runAg(t, testConfig, "greet", "--who", "you", "--greeting=hi")
	if r.stdout != "hi you\n" {
		t.Fatalf("got %+v", r)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		args     []string
		code     int
		inStderr string
	}{
		{[]string{"nope"}, 1, `unknown command "nope"`},
		{[]string{"greet"}, 2, "missing required flag --who"},
		{[]string{"greet", "--who=x", "--bad=1"}, 2, "unknown flag --bad"},
		{[]string{"greet", "--who"}, 2, "needs a value"},
		{[]string{"fail"}, 7, `command "fail" failed`},
		{[]string{"--bogus"}, 2, "unknown option"},
	}
	for _, tt := range tests {
		r := runAg(t, testConfig, tt.args...)
		if r.code != tt.code || !strings.Contains(r.stderr, tt.inStderr) {
			t.Errorf("%v: got code %d stderr %q, want %d and %q", tt.args, r.code, r.stderr, tt.code, tt.inStderr)
		}
	}
}

func TestDryRun(t *testing.T) {
	r := runAg(t, testConfig, "greet", "--who=it's", "--dry-run")
	want := "export who='it'\\''s'\nexport greeting='hello'\nset -e\necho ${greeting} ${who}\n"
	if r.code != 0 || r.stdout != want {
		t.Fatalf("got %+v", r)
	}
}

func TestListAndHelp(t *testing.T) {
	r := runAg(t, testConfig, "list")
	if r.code != 0 || !strings.Contains(r.stdout, "greet") || !strings.Contains(r.stdout, "say hello") {
		t.Fatalf("list: %+v", r)
	}
	r = runAg(t, testConfig)
	if r.code != 0 || !strings.Contains(r.stdout, "greet") {
		t.Fatalf("bare: %+v", r)
	}
	r = runAg(t, "")
	if r.code != 0 || !strings.Contains(r.stdout, "No .ag.yaml found") {
		t.Fatalf("no config: %+v", r)
	}
	for _, args := range [][]string{{"greet", "--help"}, {"help", "greet"}} {
		r = runAg(t, testConfig, args...)
		if r.code != 0 || !strings.Contains(r.stdout, "Usage: ag greet --who=value [--greeting=value]") ||
			!strings.Contains(r.stdout, `default: "hello"`) || !strings.Contains(r.stdout, "(required)") {
			t.Fatalf("%v: %+v", args, r)
		}
	}
	a := &app{env: Env{HomeDir: func() (string, error) { return "/home/u", nil }}}
	for in, want := range map[string]string{
		"/home/u/.ag.yaml":   "~/.ag.yaml",
		"/home/u/p/.ag.yaml": "~/p/.ag.yaml",
		"/home/ux/.ag.yaml":  "/home/ux/.ag.yaml",
		"/etc/.ag.yaml":      "/etc/.ag.yaml",
	} {
		if got := a.displayPath(in); got != want {
			t.Errorf("displayPath(%q) = %q, want %q", in, got, want)
		}
	}

	r = runAg(t, "", "version")
	if r.stdout != "ag v1.2.3\n" {
		t.Fatalf("version: %+v", r)
	}
}

func TestInvalidConfig(t *testing.T) {
	r := runAg(t, "- name: list\n  cmds: [ls]\n", "list")
	if r.code != 1 || !strings.Contains(r.stderr, "reserved") {
		t.Fatalf("got %+v", r)
	}
}

func TestInit(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.yaml")
	os.WriteFile(src, []byte(testConfig), 0o644)
	bad := filepath.Join(dir, "bad.yaml")
	os.WriteFile(bad, []byte("- name: x\n"), 0o644)
	home := filepath.Join(dir, "home")
	os.MkdirAll(home, 0o755)

	agInit := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := Main(append([]string{"init"}, args...), Env{
			Stdout: &out, Stderr: &errOut,
			Getenv:  func(string) string { return "" },
			Getwd:   func() (string, error) { return dir, nil },
			HomeDir: func() (string, error) { return home, nil },
		})
		return code, errOut.String()
	}

	if code, msg := agInit(); code != 2 || !strings.Contains(msg, "missing file") {
		t.Fatalf("no file: %d %q", code, msg)
	}
	if code, msg := agInit(bad); code != 1 || !strings.Contains(msg, "has no cmds") {
		t.Fatalf("bad file: %d %q", code, msg)
	}
	if code, msg := agInit(src); code != 0 {
		t.Fatalf("init: %d %q", code, msg)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".ag.yaml")); string(data) != testConfig {
		t.Fatal("config not copied")
	}
	if code, msg := agInit(src); code != 1 || !strings.Contains(msg, "already exists") {
		t.Fatalf("overwrite: %d %q", code, msg)
	}
	if code, msg := agInit(src, "--force"); code != 0 {
		t.Fatalf("force: %d %q", code, msg)
	}
}
