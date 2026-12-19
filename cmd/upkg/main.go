// Command upkg is one package command and package catalog for Arch Linux
// (with the AUR), Void Linux, Debian, Fedora, and OpenBSD.
//
// This is the Go port in progress; see docs/go-port.md. The shell version,
// ./upkg, is the reference until the port passes its checks.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sobh/upkg/internal/config"
)

// version is set at build time: go build -ldflags "-X main.version=0.4.0".
var version = "dev"

// Exit codes, as the shell version's.
const (
	exitOK          = 0
	exitUsage       = 1
	exitUnsupported = 2
	exitFailed      = 3
)

// options are the global options, before the command.
type options struct {
	dryRun  bool
	output  string
	columns string
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	settings, problems := config.Load(os.Environ(),
		config.UserFile(os.Environ()), config.SystemFile)
	for _, problem := range problems {
		errorf("%v", problem)
	}
	opts, rest, code, done := parseOptions(args)
	if done {
		return code
	}
	_ = settings
	_ = opts
	if len(rest) == 0 {
		usage(os.Stderr)
		return exitUsage
	}
	errorf("%s is not ported to Go yet; use the shell version, ./upkg.", rest[0])
	return exitUnsupported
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
			usage(os.Stdout)
			return opts, nil, exitOK, true
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}
		args = args[1:]
		for i := 1; i < len(arg); i++ {
			switch flag := arg[i]; flag {
			case 'h':
				usage(os.Stdout)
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
						errorf("Option -%c needs a value.", flag)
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
				errorf("Unknown option: -%c", flag)
				usage(os.Stderr)
				return opts, nil, exitUsage, true
			}
		}
	}
	return opts, args, 0, false
}

func usage(w *os.File) {
	fmt.Fprintln(w, "Usage: upkg [-h] [-n] [-o FORMAT] [-c COLUMNS] COMMAND [ARGUMENT...]")
	fmt.Fprintln(w, "The Go port in progress: see docs/go-port.md.")
}

func errorf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "upkg: error: "+format+"\n", args...)
}
