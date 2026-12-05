package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `
- name: greet
  description: say hello
  flags:
    - name: who
      description: who to greet
    - name: greeting
      optional: true
      default: hello
    - name: suffix
      optional: true
  cmds:
    - echo ${greeting} ${who}${suffix}
`

func TestParse(t *testing.T) {
	cfg, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	cmd, ok := cfg.Find("greet")
	if !ok || len(cmd.Flags) != 3 || cmd.Description != "say hello" {
		t.Fatalf("unexpected command: %+v", cmd)
	}
	if _, ok := cfg.Find("missing"); ok {
		t.Fatal("found a command that does not exist")
	}
}

func TestParseEmpty(t *testing.T) {
	cfg, err := Parse(nil)
	if err != nil || len(cfg.Commands) != 0 {
		t.Fatalf("got %v, %v", cfg, err)
	}
}

func TestParseErrors(t *testing.T) {
	tests := map[string]struct{ yaml, want string }{
		"unknown field":  {"- name: a\n  cmd: [ls]\n", "field cmd not found"},
		"no name":        {"- cmds: [ls]\n", "has no name"},
		"no cmds":        {"- name: a\n", "has no cmds"},
		"duplicate":      {"- name: a\n  cmds: [ls]\n- name: a\n  cmds: [ls]\n", "more than once"},
		"reserved":       {"- name: list\n  cmds: [ls]\n", "reserved"},
		"space in name":  {"- name: a b\n  cmds: [ls]\n", "spaces"},
		"bad flag name":  {"- name: a\n  cmds: [ls]\n  flags: [{name: my-flag}]\n", "letters, digits"},
		"reserved flag":  {"- name: a\n  cmds: [ls]\n  flags: [{name: PATH}]\n", "reserved"},
		"duplicate flag": {"- name: a\n  cmds: [ls]\n  flags: [{name: x}, {name: x}]\n", "more than once"},
		"not a list":     {"name: a\n", "cannot unmarshal"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	cfg, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	cmd, _ := cfg.Find("greet")

	got, err := cmd.Resolve(map[string]string{"who": "world"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"who": "world", "greeting": "hello", "suffix": ""}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}

	got, _ = cmd.Resolve(map[string]string{"who": "x", "greeting": "hi"})
	if got["greeting"] != "hi" {
		t.Errorf("given value should override default, got %q", got["greeting"])
	}

	if _, err := cmd.Resolve(nil); err == nil || !strings.Contains(err.Error(), "missing required flag --who") {
		t.Errorf("want missing flag error, got %v", err)
	}
	if _, err := cmd.Resolve(map[string]string{"who": "x", "nope": "1"}); err == nil || !strings.Contains(err.Error(), "unknown flag --nope") {
		t.Errorf("want unknown flag error, got %v", err)
	}
}

func TestResolveExpandsDefaults(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	t.Setenv("AG_TEST_VAR", "v")
	cmd := &Command{Name: "c", Flags: []Flag{
		{Name: "a", Default: "~/src"},
		{Name: "b", Default: "$AG_TEST_VAR/x"},
	}}
	got, err := cmd.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != "/home/test/src" || got["b"] != "v/x" {
		t.Fatalf("got %v", got)
	}
}

func TestLocate(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	project := filepath.Join(root, "project")
	deep := filepath.Join(project, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := Locate(deep, home); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	homeCfg := filepath.Join(home, FileName)
	os.WriteFile(homeCfg, nil, 0o644)
	if p, _ := Locate(deep, home); p != homeCfg {
		t.Fatalf("want home config, got %q", p)
	}

	projectCfg := filepath.Join(project, FileName)
	os.WriteFile(projectCfg, nil, 0o644)
	if p, _ := Locate(deep, home); p != projectCfg {
		t.Fatalf("want project config, got %q", p)
	}
}
