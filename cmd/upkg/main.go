// Command upkg is one package command and package catalog for Arch Linux
// (with the AUR), Void Linux, Debian, Fedora, and OpenBSD.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
)

// version is release-please's; packaging/local.sh sets a build's.
var version = "0.3.0" // x-release-please-version

// help is upkg -h's text, which upkg.1 and README.md follow.
//
//go:embed help.txt
var help string

// Exit codes.
const (
	exitOK          = 0
	exitUsage       = 1
	exitUnsupported = 2
	exitFailed      = 3
)

// commands are the commands, which any prefix that names only one stands
// for.
var commands = []string{
	"install", "remove", "upgrade", "search", "info", "files", "owner",
	"versions", "names", "prune", "autoremove", "group", "catalog", "help",
}

// options are the global options, before the command.
type options struct {
	dryRun  bool
	output  string
	columns string
}

// app is what a command runs with.
type app struct {
	opts     options
	settings config.Settings
	env      map[string]string
	ui       *ui.UI
	runner   *system.Runner
	system   string

	pm             pkgmgr.Backend      // the package manager, once asked for
	cat            *output.Table       // the catalog, once loaded
	catalogLoaded  bool                // whether the catalog was loaded
	popularity     map[string][]string // the popularity index's lines read so far
	indexed        map[string]bool     // the names looked for in the index
	repologyClient *repology.Client    // Repology, once asked
	relevantLast   bool                // the rows run from least to most relevant
}

func main() {
	os.Exit(run(os.Args[1:], os.Environ()))
}

func run(args, environ []string) int {
	settings, problems := config.Load(environ, config.UserFile(environ), config.SystemFile)
	if isCompletion(args) {
		u, _ := ui.Setup("text", settings, environ, ui.RealTerminal)
		a := &app{settings: settings, env: environMap(environ), ui: u, runner: system.New(true)}
		a.system = system.Detect(settings.Get("UPKG_SYSTEM"), exec.LookPath)
		return a.complete(args)
	}
	opts, rest, code, done := parseOptions(args)
	if done {
		return code
	}
	u, err := ui.Setup(opts.output, settings, environ, ui.RealTerminal)
	if err != nil {
		var problem *ui.Problem
		errors.As(err, &problem)
		fmt.Fprintf(os.Stderr, "upkg: error: %s\n", problem.Message)
		return problem.Code
	}
	for _, problem := range problems {
		u.Error("%v", problem)
	}
	if len(rest) == 0 {
		io.WriteString(os.Stderr, help)
		return exitUsage
	}
	command, err := expandCommand(rest[0], commands)
	if err != nil {
		u.Error("%v", err)
		return exitUsage
	}
	if command == "help" {
		io.WriteString(os.Stdout, help)
		return exitOK
	}
	a := &app{opts: opts, settings: settings, env: environMap(environ), ui: u, runner: system.New(opts.dryRun)}
	a.runner.Dim, a.runner.Command, a.runner.Reset = u.DryRunStyle()
	a.system = system.Detect(settings.Get("UPKG_SYSTEM"), exec.LookPath)
	if a.system == "" {
		u.Error("Unsupported system: no pacman, xbps-install, apt-get, dnf, or pkg_add.")
		return exitUnsupported
	}
	if !slices.Contains(system.Systems, a.system) {
		u.Error("Unsupported system: %s", a.system)
		return exitUnsupported
	}
	switch command {
	case "catalog":
		return a.runCatalog(rest[1:])
	case "group":
		return a.runGroup(rest[1:])
	}
	return a.runPackages(command, rest[1:])
}

func environMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		if key, value, found := strings.Cut(entry, "="); found {
			env[key] = value
		}
	}
	return env
}

// expandCommand returns the command a word names: itself, or the only one
// it is a prefix of.
func expandCommand(word string, candidates []string) (string, error) {
	var matches []string
	for _, candidate := range candidates {
		if candidate == word {
			return candidate, nil
		}
		if word != "" && strings.HasPrefix(candidate, word) {
			matches = append(matches, candidate)
		}
	}
	switch len(matches) {
	case 0:
		if word == "" {
			word = "none"
		}
		return "", fmt.Errorf("Unknown command: %s", word)
	case 1:
		return matches[0], nil
	}
	return "", fmt.Errorf("Ambiguous command '%s': %s", word, strings.Join(matches, " "))
}

// parseOptions reads the global options, as getopts does: they may be
// combined (-nV), take their value joined or apart (-ojson, -o json), and
// end at the first other word or --. It returns the options, the words
// after them, and, when it is done, the exit code.
func parseOptions(args []string) (options, []string, int, bool) {
	var opts options
	for len(args) > 0 {
		arg := args[0]
		if arg == "--" {
			return opts, args[1:], 0, false
		}
		if arg == "--help" {
			io.WriteString(os.Stdout, help)
			return opts, nil, exitOK, true
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}
		args = args[1:]
		for i := 1; i < len(arg); i++ {
			switch flag := arg[i]; flag {
			case 'h':
				io.WriteString(os.Stdout, help)
				return opts, nil, exitOK, true
			case 'V':
				fmt.Printf("upkg %s\n", version)
				return opts, nil, exitOK, true
			case 'n':
				opts.dryRun = true
			case 'o', 'c':
				value := arg[i+1:]
				if value == "" {
					if len(args) == 0 {
						fmt.Fprintf(os.Stderr, "upkg: error: Option -%c needs a value.\n", flag)
						return opts, nil, exitUsage, true
					}
					value, args = args[0], args[1:]
				}
				if flag == 'o' {
					opts.output = value
				} else {
					opts.columns = value
				}
				i = len(arg)
			default:
				fmt.Fprintf(os.Stderr, "upkg: error: Unknown option: -%c\n", flag)
				io.WriteString(os.Stderr, help)
				return opts, nil, exitUsage, true
			}
		}
	}
	return opts, args, 0, false
}
