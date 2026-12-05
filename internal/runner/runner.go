// Package runner executes ag commands with bash.
package runner

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/afraprg/ag/internal/config"
)

// Options configures how a command is run.
type Options struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Env is the base environment; flag values are added on top of it.
	Env []string
}

// Script returns the bash script for a command. It stops at the first
// failing line.
func Script(cmd *config.Command) string {
	lines := make([]string, len(cmd.Cmds))
	for i, c := range cmd.Cmds {
		// YAML block scalars (- |) keep a trailing newline; drop it.
		lines[i] = strings.TrimRight(c, "\n")
	}
	return "set -e\n" + strings.Join(lines, "\n") + "\n"
}

// DryRun returns a standalone script equivalent to what Run would execute.
func DryRun(cmd *config.Command, values map[string]string) string {
	var b strings.Builder
	for _, f := range cmd.Flags {
		fmt.Fprintf(&b, "export %s=%s\n", f.Name, shellQuote(values[f.Name]))
	}
	b.WriteString(Script(cmd))
	return b.String()
}

// Run executes cmd with bash. Flag values are passed as environment
// variables, so ${name} in the commands is expanded (and quoted) by bash.
func Run(ctx context.Context, cmd *config.Command, values map[string]string, opts Options) error {
	c := exec.CommandContext(ctx, "bash", "-c", Script(cmd), "ag "+cmd.Name)
	c.Stdin, c.Stdout, c.Stderr = opts.Stdin, opts.Stdout, opts.Stderr
	env := append([]string(nil), opts.Env...)
	for _, f := range cmd.Flags {
		env = append(env, f.Name+"="+values[f.Name])
	}
	c.Env = env
	return c.Run()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
