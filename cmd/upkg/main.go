// Command upkg is one package command and package index for Arch Linux
// (with the AUR), Void Linux, Debian, Fedora, and OpenBSD.
package main

import (
	"os"
	"os/exec"
	"strings"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/pkgmap"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
	"github.com/spf13/cobra"
)

// version is release-please's; packaging/local.sh sets a build's.
var version = "0.3.0" // x-release-please-version

// Exit codes.
const (
	exitOK          = 0
	exitUsage       = 1
	exitUnsupported = 2
	exitFailed      = 3
)

// options are the global options.
type options struct {
	version bool
	dryRun  bool
	yes     bool
	output  string
	columns string
}

// app is what a command runs with.
type app struct {
	opts     options
	settings config.Settings
	sources  config.Sources   // where each setting comes from
	problems []config.Problem // the config's
	// badSetting is the exit code of a setting the output cannot use, which
	// config reports after printing the settings.
	badSetting int
	environ    []string
	env        map[string]string
	ui         *ui.UI
	runner     *system.Runner
	system     string // the package manager's: arch, void, debian, fedora, or openbsd
	// previewSort is the field add, rm, prune, and up sort their tables by.
	previewSort string
	ready       bool           // whether setup has run
	running     *cobra.Command // the command running, for its usage

	pm             pkgmgr.Backend      // the package manager, once asked for
	pkgMap         *pkgmap.Map         // the user's packages.map, once read
	popularity     map[string][]string // the index's popularity fields read so far
	indexed        map[string]bool     // the names looked for in the index
	repologyClient *repology.Client    // Repology, once asked
	relevantLast   bool                // the rows run from least to most relevant
}

func main() {
	os.Exit(run(os.Args[1:], os.Environ()))
}

func run(args, environ []string) int {
	settings, sources, problems := config.Load(environ, config.UserFile(environ), config.SystemFile)
	// Until a command's setup, and for completion: text, and no changes.
	u, _ := ui.Setup("text", settings, environ, ui.RealTerminal)
	a := &app{settings: settings, sources: sources, problems: problems, environ: environ, env: environMap(environ),
		ui: u, runner: system.New(true)}
	a.system = system.Detect(settings.Get("UPKG_SYSTEM"), exec.LookPath)
	root := a.commandTree()
	root.SetArgs(args)
	return a.exitCode(root.Execute())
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
