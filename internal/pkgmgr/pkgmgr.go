// Package pkgmgr runs each system's package manager: installing, removing,
// and updating packages, and querying them as records, the same fields on
// every system.
package pkgmgr

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/system"
)

// Records are rows of fields. Search records have five, info records
// eight; AUR records add, after them, two empty fields, the AUR's votes and
// popularity, and "flagged" when flagged out of date.
type Records [][]string

// Backend is a system's package manager.
type Backend interface {
	// Install installs packages.
	Install(r *system.Runner, names []string, o InstallOptions) error
	// Preview returns what installing the names would add, dependencies
	// included: name, version, repository, size, and description.
	Preview(names []string, o InstallOptions) (Records, error)
	// Remove removes packages, and the dependencies they alone needed.
	// With cascade, it removes the packages that depend on them too.
	Remove(r *system.Runner, names []string, cascade bool) error
	// Mark records installed packages as dependencies, which autoremove
	// removes once nothing needs them, or else as installed by name.
	Mark(r *system.Runner, names []string, asDeps bool) error
	// Upgrade syncs the package lists and upgrades every package; once
	// confirmed, after PreviewUpgrade, the package manager does not ask
	// again, nor syncs again what the preview synced.
	Upgrade(r *system.Runner, o UpgradeOptions) error
	// PreviewRemove returns what Remove would remove, the dependencies
	// nothing else needs included, as Inventory gives them.
	PreviewRemove(names []string, cascade bool) (Records, error)
	// PreviewPrune returns what Autoremove would remove, as Inventory
	// gives them.
	PreviewPrune() (Records, error)
	// PreviewUpgrade returns what Upgrade would upgrade, to which version,
	// as Inventory gives them; it may sync the package lists first, as
	// Upgrade does.
	PreviewUpgrade(r *system.Runner, o UpgradeOptions) (Records, error)
	// Search returns name, version, repository, installed, description.
	Search(term string) (Records, error)
	// Info returns name, version, repository, size, license, url,
	// depends, description.
	Info(names []string) (Records, error)
	// Inventory returns name, version, repository, size in bytes,
	// explicit ("yes" when installed by name, "no" as a dependency), and
	// description of the installed packages, or of those named.
	Inventory(names []string) (Records, error)
	// Files returns package and path of installed packages' files.
	Files(names []string) (Records, error)
	// Owner returns path, package, and version of the package owning a
	// file.
	Owner(path string) (Records, error)
	// Installed returns the installed packages' names.
	Installed() []string
	// Available returns every installable package's name.
	Available() []string
	// Upgradable returns the installed packages with a newer version.
	Upgradable() []string
	// Has reports whether the package manager has a package of the name.
	Has(name string) bool
	// Clean removes downloaded packages.
	Clean(r *system.Runner, p CleanOptions) error
	// Autoremove removes the packages nothing needs any more.
	Autoremove(r *system.Runner) error
}

// InstallOptions are install's: install the packages again, and install
// them as dependencies, which autoremove removes once nothing needs them;
// those installed already keep how they were installed.
type InstallOptions struct {
	Reinstall bool
	AsDeps    bool
}

// UpgradeOptions are up's: Confirmed after upkg asked, so that the package
// manager does not ask again; Repos and Builds, what to upgrade: the
// packages from the repositories, and those built here from recipes, as the
// AUR's on Arch.
type UpgradeOptions struct {
	Confirmed     bool
	Repos, Builds bool
}

// Builder is a backend that builds packages from recipes, as yay and paru
// build the AUR's on Arch.
type Builder interface {
	// UpgradeBuilds upgrades the packages built here, after asking itself.
	UpgradeBuilds(r *system.Runner) error
}

// CleanOptions are clean's: all of them, the versions to keep, and only
// those of uninstalled packages.
type CleanOptions struct {
	All         bool
	Keep        string
	Uninstalled bool
}

// Env is what the backends need from upkg.
type Env struct {
	Settings map[string]string // the settings that are set
	Info     func(format string, args ...any)
	LookPath func(string) (string, error)
	Cache    string // the cache's directory
}

// For returns a system's backend.
func For(name string, env Env) Backend {
	switch name {
	case "arch":
		return &arch{env: env, aur: newAUR()}
	case "void":
		return &void{env: env}
	case "debian":
		return &debian{env: env}
	case "fedora":
		return &fedora{env: env}
	case "openbsd":
		return &openbsd{env: env}
	}
	return nil
}

// yesOptions are the options that make a package manager answer its own
// questions: pacman and its AUR helpers take each question's default.
var yesOptions = map[string]string{
	"pacman": "--noconfirm", "yay": "--noconfirm", "paru": "--noconfirm",
	"xbps-install": "-y", "xbps-remove": "-y", "apt-get": "-y", "dnf": "-y",
	"pkg_add": "-I", "pkg_delete": "-I",
}

// Yes returns a command with its package manager's option to answer its
// own questions, after the command's name; other commands stay as they are.
func Yes(args []string) []string {
	if len(args) == 0 {
		return args
	}
	option, ok := yesOptions[filepath.Base(args[0])]
	if !ok || len(args) > 1 && args[1] == option {
		return args
	}
	return append([]string{args[0], option}, args[1:]...)
}

// yesIf returns a command, with its package manager's option to answer
// its own questions when confirmed.
func yesIf(confirmed bool, args ...string) []string {
	if confirmed {
		return Yes(args)
	}
	return args
}

// Status is a query whose package manager failed: its exit status. Its
// messages went to stderr already.
type Status int

func (s Status) Error() string { return "exit status " + strconv.Itoa(int(s)) }

// query runs a package manager's query in the C locale, its stderr to
// upkg's; it returns its stdout and, when it failed, its Status.
func query(args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = queryEnv(args[0])
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), Status(exit.ExitCode())
	}
	if err != nil {
		return out.String(), Status(127)
	}
	return out.String(), nil
}

// quiet runs a command, its stderr discarded, and returns its stdout and
// whether it succeeded.
func quiet(args ...string) (string, bool) {
	var out bytes.Buffer
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = queryEnv(args[0])
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	err := cmd.Run()
	return out.String(), err == nil
}

// silent runs a query as quiet does, its stderr discarded, but with its
// exit status: for previews, whose failures the command after them
// reports.
func silent(args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = queryEnv(args[0])
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), Status(exit.ExitCode())
	}
	if err != nil {
		return out.String(), Status(127)
	}
	return out.String(), nil
}

// queryEnv returns a query's environment: the C locale, and for pacman
// COLUMNS=0, as an exported COLUMNS makes pacman wrap descriptions, even
// into a pipe.
func queryEnv(command string) []string {
	env := append(os.Environ(), "LC_ALL=C")
	if command == "pacman" {
		env = append(env, "COLUMNS=0")
	}
	return env
}

// lines splits output into its non-empty lines.
func lines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// uniqueSorted returns names once each, in byte order.
func uniqueSorted(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range names {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// bytesOf returns a size, such as "4284.55 KiB", "5388KB", or "12 MB", in
// bytes, or "" for none, such as a meta package's.
func bytesOf(size string) string {
	size = strings.TrimSpace(size)
	if size == "" {
		return ""
	}
	end := 0
	for end < len(size) && (size[end] >= '0' && size[end] <= '9' || size[end] == '.') {
		end++
	}
	number, _ := strconv.ParseFloat(size[:end], 64)
	unit := strings.ToUpper(strings.TrimSpace(size[end:]))
	switch {
	case strings.HasPrefix(unit, "K"):
		number *= 1 << 10
	case strings.HasPrefix(unit, "M"):
		number *= 1 << 20
	case strings.HasPrefix(unit, "G"):
		number *= 1 << 30
	}
	if number == 0 {
		return ""
	}
	return strconv.FormatInt(int64(math.Round(number)), 10)
}
