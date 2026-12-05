package runner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/afraprg/ag/internal/config"
)

func run(t *testing.T, cmd *config.Command, values map[string]string) (string, string, error) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), cmd, values, Options{Stdout: &stdout, Stderr: &stderr, Env: os.Environ()})
	return stdout.String(), stderr.String(), err
}

func TestRunSubstitutesFlags(t *testing.T) {
	cmd := &config.Command{
		Name:  "t",
		Flags: []config.Flag{{Name: "x"}},
		Cmds:  []string{`echo "${x}|${x}"`, `printf '%s\n' $x | wc -l | tr -d ' '`},
	}
	// Values with spaces, quotes and shell syntax must arrive unchanged.
	out, _, err := run(t, cmd, map[string]string{"x": `a b'"; $(echo hi)`})
	if err != nil {
		t.Fatal(err)
	}
	want := "a b'\"; $(echo hi)|a b'\"; $(echo hi)\n4\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestRunStopsOnFirstError(t *testing.T) {
	cmd := &config.Command{Name: "t", Cmds: []string{"echo one", "exit 3", "echo two"}}
	out, _, err := run(t, cmd, nil)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("want exit code 3, got %v", err)
	}
	if out != "one\n" {
		t.Fatalf("got %q", out)
	}
}

func TestScriptTrimsBlockScalars(t *testing.T) {
	cmd := &config.Command{Cmds: []string{"for i in 1 2; do\n  echo $i\ndone\n", "echo end"}}
	want := "set -e\nfor i in 1 2; do\n  echo $i\ndone\necho end\n"
	if got := Script(cmd); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRunStderr(t *testing.T) {
	cmd := &config.Command{Name: "t", Cmds: []string{"echo oops >&2"}}
	_, stderr, err := run(t, cmd, nil)
	if err != nil || stderr != "oops\n" {
		t.Fatalf("got %q, %v", stderr, err)
	}
}

func TestDryRun(t *testing.T) {
	cmd := &config.Command{
		Name:  "t",
		Flags: []config.Flag{{Name: "x"}},
		Cmds:  []string{"echo ${x}"},
	}
	got := DryRun(cmd, map[string]string{"x": "it's"})
	want := "export x='it'\\''s'\nset -e\necho ${x}\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, err := exec.LookPath("bash"); err == nil {
		out, err := exec.Command("bash", "-c", got).Output()
		if err != nil || strings.TrimSpace(string(out)) != "it's" {
			t.Fatalf("dry-run script output %q, %v", out, err)
		}
	}
}
