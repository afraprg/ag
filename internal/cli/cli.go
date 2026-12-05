// Package cli implements ag's command line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/afraprg/ag/internal/config"
	"github.com/afraprg/ag/internal/runner"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// Env is everything the CLI needs from the outside world, so it can be
// replaced in tests.
type Env struct {
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Environ []string
	Getenv  func(string) string
	Getwd   func() (string, error)
	HomeDir func() (string, error)
	Version string
}

// OSEnv returns an Env backed by the real process environment.
func OSEnv(version string) Env {
	return Env{
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Environ: os.Environ(),
		Getenv:  os.Getenv,
		Getwd:   os.Getwd,
		HomeDir: os.UserHomeDir,
		Version: version,
	}
}

const usage = `ag runs named groups of shell commands defined in a .ag.yaml file.

Usage:
  ag <command> [--flag=value ...]   run a command
  ag <command> --dry-run            print the script without running it
  ag <command> --help               show a command's flags
  ag list                           list available commands
  ag init <file> [--force]          install <file> as ~/.ag.yaml
  ag version                        print the version

Config lookup: $AG_CONFIG, then the nearest .ag.yaml in the current
directory or its parents, then ~/.ag.yaml.
`

// Main runs ag with the given arguments (without the program name) and
// returns the process exit code.
func Main(args []string, env Env) int {
	a := &app{env: env}
	return a.run(args)
}

type app struct{ env Env }

func (a *app) errorf(code int, format string, args ...any) int {
	fmt.Fprintf(a.env.Stderr, "ag: "+format+"\n", args...)
	return code
}

func (a *app) run(args []string) int {
	if len(args) == 0 {
		return a.list(true)
	}
	switch args[0] {
	case "-h", "--help", "help":
		if len(args) > 1 {
			return a.commandHelp(args[1])
		}
		fmt.Fprint(a.env.Stdout, usage)
		return exitOK
	case "-v", "--version", "version":
		fmt.Fprintf(a.env.Stdout, "ag %s\n", a.env.Version)
		return exitOK
	case "list":
		return a.list(false)
	case "init":
		return a.init(args[1:])
	}
	if strings.HasPrefix(args[0], "-") {
		return a.errorf(exitUsage, "unknown option %q (run 'ag help' for usage)", args[0])
	}
	return a.runCommand(args[0], args[1:])
}

func (a *app) loadConfig() (*config.Config, error) {
	if p := a.env.Getenv("AG_CONFIG"); p != "" {
		return config.Load(p)
	}
	wd, _ := a.env.Getwd()
	home, _ := a.env.HomeDir()
	p, err := config.Locate(wd, home)
	if err != nil {
		return nil, err
	}
	return config.Load(p)
}

func (a *app) list(bare bool) int {
	cfg, err := a.loadConfig()
	if errors.Is(err, config.ErrNotFound) {
		if bare {
			fmt.Fprint(a.env.Stdout, usage)
		}
		fmt.Fprintf(a.env.Stdout, "\nNo %s found. Create one in this directory or run 'ag init <file>'.\n", config.FileName)
		return exitOK
	}
	if err != nil {
		return a.errorf(exitError, "%v", err)
	}
	fmt.Fprintf(a.env.Stdout, "Commands (%s):\n", a.displayPath(cfg.Path))
	tw := tabwriter.NewWriter(a.env.Stdout, 0, 0, 3, ' ', 0)
	for _, c := range cfg.Commands {
		fmt.Fprintf(tw, "  %s\t%s\n", c.Name, c.Description)
	}
	tw.Flush()
	if bare {
		fmt.Fprintln(a.env.Stdout, "\nRun 'ag <command> --help' for a command's flags, or 'ag help' for usage.")
	}
	return exitOK
}

// displayPath shortens paths under the home directory to ~/...
func (a *app) displayPath(p string) string {
	home, err := a.env.HomeDir()
	if err != nil || home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return p
}

func (a *app) commandHelp(name string) int {
	cfg, err := a.loadConfig()
	if err != nil {
		return a.errorf(exitError, "%v", err)
	}
	cmd, ok := cfg.Find(name)
	if !ok {
		return a.unknownCommand(name)
	}
	a.printCommandHelp(cmd)
	return exitOK
}

func (a *app) printCommandHelp(cmd *config.Command) {
	w := a.env.Stdout
	fmt.Fprintf(w, "Usage: ag %s", cmd.Name)
	for _, f := range cmd.Flags {
		if f.Required() {
			fmt.Fprintf(w, " --%s=value", f.Name)
		} else {
			fmt.Fprintf(w, " [--%s=value]", f.Name)
		}
	}
	fmt.Fprintln(w)
	if cmd.Description != "" {
		fmt.Fprintf(w, "\n%s\n", cmd.Description)
	}
	if len(cmd.Flags) > 0 {
		fmt.Fprintln(w, "\nFlags:")
		tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
		for _, f := range cmd.Flags {
			var notes []string
			if f.Required() {
				notes = append(notes, "required")
			}
			if f.Default != "" {
				notes = append(notes, fmt.Sprintf("default: %q", f.Default))
			}
			desc := f.Description
			if len(notes) > 0 {
				desc = strings.TrimSpace(desc + " (" + strings.Join(notes, ", ") + ")")
			}
			fmt.Fprintf(tw, "  --%s\t%s\n", f.Name, desc)
		}
		tw.Flush()
	}
}

func (a *app) unknownCommand(name string) int {
	return a.errorf(exitError, "unknown command %q (run 'ag list' to see available commands)", name)
}

func (a *app) init(args []string) int {
	var src string
	force := false
	for _, arg := range args {
		switch {
		case arg == "--force" || arg == "-f":
			force = true
		case strings.HasPrefix(arg, "-"):
			return a.errorf(exitUsage, "init: unknown option %q", arg)
		case src != "":
			return a.errorf(exitUsage, "init: expected one file, got %q and %q", src, arg)
		default:
			src = arg
		}
	}
	if src == "" {
		return a.errorf(exitUsage, "init: missing file (usage: ag init <file> [--force])")
	}
	// Validate before installing so a broken file never replaces a working one.
	if _, err := config.Load(src); err != nil {
		return a.errorf(exitError, "init: %v", err)
	}
	home, err := a.env.HomeDir()
	if err != nil {
		return a.errorf(exitError, "init: %v", err)
	}
	dst := filepath.Join(home, config.FileName)
	if _, err := os.Stat(dst); err == nil && !force {
		return a.errorf(exitError, "init: %s already exists (use --force to overwrite)", dst)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return a.errorf(exitError, "init: %v", err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return a.errorf(exitError, "init: %v", err)
	}
	fmt.Fprintf(a.env.Stdout, "Installed %s as %s\n", src, dst)
	return exitOK
}

type invocation struct {
	values map[string]string
	help   bool
	dryRun bool
}

// parseArgs parses a command's arguments: --name=value, --name value,
// --dry-run and --help.
func parseArgs(args []string) (invocation, error) {
	inv := invocation{values: map[string]string{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-h", "--help":
			inv.help = true
			continue
		case "--dry-run":
			inv.dryRun = true
			continue
		}
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			return inv, fmt.Errorf("unexpected argument %q (flags look like --name=value)", arg)
		}
		name, value, hasValue := strings.Cut(arg[2:], "=")
		if name == "" {
			return inv, fmt.Errorf("invalid flag %q", arg)
		}
		if !hasValue {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return inv, fmt.Errorf("flag --%s needs a value (--%s=value)", name, name)
			}
			i++
			value = args[i]
		}
		if _, dup := inv.values[name]; dup {
			return inv, fmt.Errorf("flag --%s given more than once", name)
		}
		inv.values[name] = value
	}
	return inv, nil
}

func (a *app) runCommand(name string, args []string) int {
	inv, err := parseArgs(args)
	if err != nil {
		return a.errorf(exitUsage, "%v", err)
	}
	cfg, err := a.loadConfig()
	if errors.Is(err, config.ErrNotFound) {
		return a.errorf(exitError, "%v (create one or run 'ag init <file>')", err)
	}
	if err != nil {
		return a.errorf(exitError, "%v", err)
	}
	cmd, ok := cfg.Find(name)
	if !ok {
		return a.unknownCommand(name)
	}
	if inv.help {
		a.printCommandHelp(cmd)
		return exitOK
	}
	values, err := cmd.Resolve(inv.values)
	if err != nil {
		return a.errorf(exitUsage, "%v (run 'ag %s --help')", err, name)
	}
	if inv.dryRun {
		fmt.Fprint(a.env.Stdout, runner.DryRun(cmd, values))
		return exitOK
	}

	// Let Ctrl-C reach the child script and report its exit status instead of
	// ag dying first. Handled signals are reset to default in the child.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	err = runner.Run(context.Background(), cmd, values, runner.Options{
		Stdin:  a.env.Stdin,
		Stdout: a.env.Stdout,
		Stderr: a.env.Stderr,
		Env:    a.env.Environ,
	})
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code < 0 { // killed by a signal
			code = exitError
		}
		return a.errorf(code, "command %q failed: %v", name, err)
	}
	if err != nil {
		return a.errorf(exitError, "command %q: %v", name, err)
	}
	return exitOK
}
