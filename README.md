# AG

![GO Version](https://img.shields.io/github/go-mod/go-version/afraprg/ag?style=for-the-badge) ![TAG](https://img.shields.io/github/v/tag/afraprg/ag?sort=semver&style=for-the-badge) ![CI](https://img.shields.io/github/actions/workflow/status/afraprg/ag/ci.yml?branch=main&style=for-the-badge)

## Introduction

**ag** is a small command line tool similar to **make**: you give a group of shell commands a name, describe the flags it takes, and then run it with `ag <name> --flag=value`.

![ag demo](docs/demo.gif)

## Installation

The latest release is **v1.1.1**. Building from source needs **Go 1.27** or newer.

### Go

    go install github.com/afraprg/ag@v1.1.1    # or @latest

### Prebuilt binaries

Download the archive for your OS from the [Releases page](https://github.com/afraprg/ag/releases), extract it, and move `ag` to a directory on your `PATH` (for example `/usr/local/bin`).

### Build from source

    go build .
    mv ag /usr/local/bin/ag

### Docker

Put a `.ag.yaml` file in `<your_config_path>`, then:

    docker pull mostafahosseinime/ag
    docker run --rm -it -v <your_config_path>:/root mostafahosseinime/ag:latest <command> [--flag=value ...]

## Config

A config file is a YAML list of commands:

```yaml
- name: glcp
  description: create a Go project and open it in GoLand
  flags:
    - name: pn
      description: project name
      default: project1
    - name: pt
      description: parent directory
      optional: true
      default: ~/go/src
  cmds:
    - mkdir -p "${pt}/${pn}"
    - cd "${pt}/${pn}"
    - git init
    - touch main.go
    - git add .
    - goland .
```

| Field | Meaning |
| --- | --- |
| `name` | The command name you type after `ag`. It can't be one of the built-ins: `init`, `list`, `help`, `version`. |
| `description` | Shown by `ag list` and `ag <command> --help`. |
| `flags[].name` | Used as `--name=value` and as `${name}` in `cmds`. Letters, digits and `_` only. |
| `flags[].default` | Used when the flag isn't given. `~` and `$VARS` in defaults are expanded. |
| `flags[].optional` | A flag with no default is required unless `optional: true`. If it isn't given, it's empty. |
| `cmds` | Shell lines run in order by `bash`. ag stops at the first line that fails. |

If a command contains `: ` (colon and space), YAML needs it quoted (`- "echo 'a: b'"`) or written as a block (`- |` followed by the command on the next line). Blocks are also handy for multi-line commands.

Flag values are passed to the script as environment variables, so bash expands `${name}` itself. Put quotes around them (`"${name}"`) when a value may contain spaces.

### Where ag looks for the config

1. The file in the `AG_CONFIG` environment variable, if set
2. The nearest `.ag.yaml` in the current directory or one of its parents (one per project, like a `Makefile`)
3. `~/.ag.yaml`

To install a config as your global `~/.ag.yaml`:

    ag init your_config.yaml          # use --force to replace an existing one

## Usage

    ag                                  # list commands
    ag list                             # list commands
    ag glcp --help                      # show a command's flags
    ag glcp --pn=example --pt ~/code    # run it (--flag=value or --flag value)
    ag glcp --pn=example --dry-run      # print the script without running it
    ag version

ag exits with the exit code of the failing command, so you can use it in scripts.

There is an [example config](.docker/.ag.yaml) in this repository.

## Releasing

Push a tag such as `v1.2.0`. GitHub Actions runs the tests and publishes binaries for Linux and macOS with [GoReleaser](https://goreleaser.com).

## License

[MIT](LICENSE)
