// Package config loads and validates ag configuration files.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName is the name of the config file ag looks for.
const FileName = ".ag.yaml"

// ErrNotFound is returned by Locate when no config file exists.
var ErrNotFound = errors.New("no " + FileName + " found")

// Flag is a named value a command accepts as --name=value.
type Flag struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Optional    bool   `yaml:"optional"`
	Default     string `yaml:"default"`
}

// Required reports whether the flag must be given on the command line.
func (f Flag) Required() bool { return !f.Optional && f.Default == "" }

// Command is a named group of shell commands.
type Command struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Flags       []Flag   `yaml:"flags"`
	Cmds        []string `yaml:"cmds"`
}

// Config is a parsed config file.
type Config struct {
	Path     string
	Commands []Command
}

// Find returns the command with the given name.
func (c *Config) Find(name string) (*Command, bool) {
	for i := range c.Commands {
		if c.Commands[i].Name == name {
			return &c.Commands[i], true
		}
	}
	return nil, false
}

// ReservedCommands are names used by ag's built-in commands.
var ReservedCommands = map[string]bool{"init": true, "list": true, "help": true, "version": true}

// Flag values are exported to the script as environment variables, so flag
// names must be valid shell variable names and must not clobber variables the
// shell depends on.
var (
	identRe       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reservedFlags = map[string]bool{
		"help": true, "PATH": true, "HOME": true, "IFS": true, "PWD": true,
		"OLDPWD": true, "SHELL": true, "CDPATH": true, "ENV": true, "BASH_ENV": true,
		"SHELLOPTS": true, "BASHOPTS": true, "GLOBIGNORE": true, "PS4": true,
	}
)

// Locate finds the config file to use: the nearest .ag.yaml in dir or one of
// its parents, falling back to home/.ag.yaml.
func Locate(dir, home string) (string, error) {
	for dir != "" {
		p := filepath.Join(dir, FileName)
		if isFile(p) {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if home != "" {
		if p := filepath.Join(home, FileName); isFile(p) {
			return p, nil
		}
	}
	return "", ErrNotFound
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// Load reads, parses and validates the config file at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	cfg.Path = path
	return cfg, nil
}

// Parse parses and validates config file contents.
func Parse(data []byte) (*Config, error) {
	var cmds []Command
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cmds); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	cfg := &Config{Commands: cmds}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	var errs []error
	seen := map[string]bool{}
	for i, cmd := range c.Commands {
		switch {
		case cmd.Name == "":
			errs = append(errs, fmt.Errorf("command #%d has no name", i+1))
			continue
		case strings.ContainsAny(cmd.Name, " \t\n") || strings.HasPrefix(cmd.Name, "-"):
			errs = append(errs, fmt.Errorf("command %q: name must not contain spaces or start with '-'", cmd.Name))
		case ReservedCommands[cmd.Name]:
			errs = append(errs, fmt.Errorf("command %q: name is reserved for a built-in command", cmd.Name))
		case seen[cmd.Name]:
			errs = append(errs, fmt.Errorf("command %q is defined more than once", cmd.Name))
		}
		seen[cmd.Name] = true
		if len(cmd.Cmds) == 0 {
			errs = append(errs, fmt.Errorf("command %q has no cmds", cmd.Name))
		}
		flagSeen := map[string]bool{}
		for _, f := range cmd.Flags {
			switch {
			case !identRe.MatchString(f.Name):
				errs = append(errs, fmt.Errorf("command %q: flag %q must contain only letters, digits and underscores", cmd.Name, f.Name))
			case reservedFlags[f.Name]:
				errs = append(errs, fmt.Errorf("command %q: flag name %q is reserved", cmd.Name, f.Name))
			case flagSeen[f.Name]:
				errs = append(errs, fmt.Errorf("command %q: flag %q is defined more than once", cmd.Name, f.Name))
			}
			flagSeen[f.Name] = true
		}
	}
	return errors.Join(errs...)
}

// Resolve combines the flag values given on the command line with the
// command's defaults. It returns a value for every declared flag.
func (c *Command) Resolve(given map[string]string) (map[string]string, error) {
	declared := map[string]bool{}
	for _, f := range c.Flags {
		declared[f.Name] = true
	}
	for name := range given {
		if !declared[name] {
			return nil, fmt.Errorf("unknown flag --%s for command %q", name, c.Name)
		}
	}

	values := make(map[string]string, len(c.Flags))
	for _, f := range c.Flags {
		if v, ok := given[f.Name]; ok {
			values[f.Name] = v
			continue
		}
		if f.Required() {
			return nil, fmt.Errorf("missing required flag --%s for command %q", f.Name, c.Name)
		}
		values[f.Name] = expandDefault(f.Default)
	}
	return values, nil
}

// expandDefault expands a leading ~ and $VAR references in a default value,
// the way the shell would have when defaults were pasted into the script.
func expandDefault(s string) string {
	if s == "~" || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			s = home + s[1:]
		}
	}
	return os.ExpandEnv(s)
}
