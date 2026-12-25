// Package system detects which system upkg acts for, and runs commands on
// it: as the user, as root through doas or sudo, or as a dry run that only
// prints them.
package system

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Systems are the systems upkg supports.
var Systems = []string{"arch", "void", "debian", "fedora", "openbsd"}

// managers are the commands that tell each system apart, in the order they
// are looked for.
var managers = []struct{ command, system string }{
	{"pacman", "arch"}, {"xbps-install", "void"}, {"apt-get", "debian"},
	{"dnf", "fedora"}, {"pkg_add", "openbsd"},
}

// Detect returns the system to act for: override when it is set, else the
// one whose package manager is installed, else "".
func Detect(override string, lookPath func(string) (string, error)) string {
	if override != "" {
		return override
	}
	for _, m := range managers {
		if _, err := lookPath(m.command); err == nil {
			return m.system
		}
	}
	return ""
}

// Quote writes arguments as shell words, quoting those that need it, as
// dry runs print them.
func Quote(args ...string) string {
	words := make([]string, len(args))
	for i, arg := range args {
		if arg == "" || strings.IndexFunc(arg, unsafe) >= 0 {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		words[i] = arg
	}
	return strings.Join(words, " ")
}

// unsafe reports a character that needs quoting in a shell word.
func unsafe(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	}
	return !strings.ContainsRune("_./:=@%+,-", r)
}

// ErrNoRoot is returned when root is needed and neither doas nor sudo is
// installed.
var ErrNoRoot = errors.New("No doas or sudo found.")

// Failed is a command that ran and failed.
type Failed struct {
	Args   []string
	Status int
}

func (f *Failed) Error() string {
	return fmt.Sprintf("Failed with status %d: %s", f.Status, Quote(f.Args...))
}

// Runner runs commands, or with DryRun prints them.
type Runner struct {
	DryRun bool
	Out    io.Writer // dry runs, and the commands' output
	Err    io.Writer
	In     io.Reader
	// Dim and Command are the SGR sequences of the dry run's label and
	// command, or "".
	Dim, Command, Reset string
	// IsRoot and LookPath are os.Geteuid() == 0 and exec.LookPath, for
	// tests.
	IsRoot   func() bool
	LookPath func(string) (string, error)
	// Rewrite, when set, changes each command before it runs or prints,
	// before doas or sudo: such as to give a package manager its option to
	// answer its questions itself.
	Rewrite func(args []string) []string
}

// New returns a runner on the process's standard streams.
func New(dryRun bool) *Runner {
	return &Runner{
		DryRun: dryRun, Out: os.Stdout, Err: os.Stderr, In: os.Stdin,
		IsRoot:   func() bool { return os.Geteuid() == 0 },
		LookPath: exec.LookPath,
	}
}

// Run runs a command, with the terminal's streams, or prints it in a dry
// run.
func (r *Runner) Run(args ...string) error {
	return r.run(r.rewrite(args))
}

func (r *Runner) rewrite(args []string) []string {
	if r.Rewrite == nil {
		return args
	}
	return r.Rewrite(args)
}

func (r *Runner) run(args []string) error {
	if r.DryRun {
		_, err := fmt.Fprintf(r.Out, "%sDry run:%s %s%s%s\n",
			r.Dim, r.Reset, r.Command, Quote(args...), r.Reset)
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = r.In, r.Out, r.Err
	if err := cmd.Run(); err != nil {
		status := 1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			status = exit.ExitCode()
		}
		return &Failed{Args: args, Status: status}
	}
	return nil
}

// RootCommand returns the command that gives root, doas else sudo, or ""
// for root itself.
func (r *Runner) RootCommand() (string, error) {
	if r.IsRoot() {
		return "", nil
	}
	for _, command := range []string{"doas", "sudo"} {
		if _, err := r.LookPath(command); err == nil {
			return command, nil
		}
	}
	return "", ErrNoRoot
}

// RunRoot runs a command as root.
func (r *Runner) RunRoot(args ...string) error {
	root, err := r.RootCommand()
	if err != nil {
		return err
	}
	args = r.rewrite(args)
	if root != "" {
		args = append([]string{root}, args...)
	}
	return r.run(args)
}
