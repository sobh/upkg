package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// exitError ends a command with an exit code, once it has printed why.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit %d", int(e)) }

// exit returns a command's exit code as its error.
func exit(code int) error {
	if code == exitOK {
		return nil
	}
	return exitError(code)
}

// usageError is a mistake in a command's options or arguments, which
// prints the command's usage after it.
type usageError struct {
	message string
	cmd     *cobra.Command
}

func (e *usageError) Error() string { return e.message }

// exitCode prints what a command's error needs printed, and returns its
// exit code.
func (a *app) exitCode(err error) int {
	var code exitError
	var usage *usageError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &code):
		return int(code)
	case errors.As(err, &usage):
		a.ui.Error("%s", usage.message)
		fmt.Fprintf(os.Stderr, "Usage: %s\n", useLine(usage.cmd))
		return exitUsage
	}
	a.ui.Error("%v", err)
	return exitUsage
}

// usage reports a mistake in the arguments of the command running, and
// returns exitUsage.
func (a *app) usage(format string, args ...any) int {
	a.ui.Error(format, args...)
	if a.running != nil {
		fmt.Fprintf(os.Stderr, "Usage: %s\n", useLine(a.running))
	}
	return exitUsage
}

// flagError words pflag's errors as upkg does.
func flagError(cmd *cobra.Command, err error) error {
	var unknown *pflag.NotExistError
	var noValue *pflag.ValueRequiredError
	switch {
	case errors.As(err, &unknown):
		return &usageError{"Unknown option: " + optionName(unknown.GetSpecifiedShortnames(),
			unknown.GetSpecifiedName()), cmd}
	case errors.As(err, &noValue):
		return &usageError{"Option " + optionName(noValue.GetSpecifiedShortnames(),
			noValue.GetSpecifiedName()) + " needs a value.", cmd}
	}
	return &usageError{err.Error(), cmd}
}

// name returns the running command's name, after its parents'.
func (a *app) name() string {
	return strings.TrimPrefix(a.running.CommandPath(), a.running.Root().Name()+" ")
}

// optionName returns an option as it was given: -x, or --name.
func optionName(short, long string) string {
	if short != "" {
		return "-" + short
	}
	return "--" + long
}

// useLine returns a command's usage: its parents' names, then its own
// usage.
func useLine(cmd *cobra.Command) string {
	if !cmd.HasParent() {
		return cmd.Use
	}
	return cmd.Parent().CommandPath() + " " + cmd.Use
}

// details are a command's help: what it does, and examples.
type details struct {
	long, example string
}

// command returns a command of the tree: its usage, its description, its
// help, its arguments' completion, and what it runs, which returns an
// exit code.
func (a *app) command(use, short string, d details, args cobra.CompletionFunc, run func(args []string) int) *cobra.Command {
	if args == nil {
		args = cobra.NoFileCompletions
	}
	return &cobra.Command{Use: use, Short: short, Long: d.long, Example: d.example,
		ValidArgsFunction: args,
		RunE: func(cmd *cobra.Command, words []string) error {
			a.running = cmd
			return exit(run(words))
		}}
}

// parent returns a command with subcommands, which runs alone when there
// are no words, else prints its help, and else reports the unknown one.
func (a *app) parent(use, short string, d details, alone func() int) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, Long: d.long, Example: d.example,
		ValidArgsFunction: completeAliases, Args: cobra.ArbitraryArgs}
	cmd.RunE = func(cmd *cobra.Command, words []string) error {
		a.running = cmd
		if len(words) == 0 && alone != nil {
			return exit(alone())
		}
		return a.dispatch(cmd, words)
	}
	// Options after the subcommand's word are its own.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

// dispatch runs the subcommand a word names, which cobra leaves to the
// parent when it came after --; with no word, prints the parent's help;
// else it reports the unknown word, and the commands it may be a
// misspelling of.
func (a *app) dispatch(cmd *cobra.Command, words []string) error {
	if len(words) > 0 {
		for _, sub := range cmd.Commands() {
			if sub.Name() == words[0] || sub.HasAlias(words[0]) {
				again := append(strings.Fields(cmd.CommandPath())[1:], sub.Name())
				cmd.Root().SetArgs(append(again, words[1:]...))
				return cmd.Root().Execute()
			}
		}
	}
	if err := a.setup(cmd, nil); err != nil {
		return err
	}
	if len(words) == 0 {
		writeHelp(os.Stdout, cmd)
		return nil
	}
	message := "Unknown command: " + words[0]
	if suggestions := suggest(cmd, words[0]); len(suggestions) > 0 {
		message += " (did you mean " + strings.Join(suggestions, " or ") + "?)"
	}
	return &usageError{message, cmd}
}

// suggest returns the subcommands a word may be a misspelling of: those
// with a name or alias it starts, or one edit from it, two for names
// longer than four letters.
func suggest(cmd *cobra.Command, word string) []string {
	var found []string
	for _, sub := range cmd.Commands() {
		if !sub.IsAvailableCommand() {
			continue
		}
		for _, name := range append([]string{sub.Name()}, sub.Aliases...) {
			limit := 1
			if len(name) > 4 {
				limit = 2
			}
			if (len(word) > 1 && strings.HasPrefix(name, word)) || edits(word, name) <= limit {
				found = append(found, sub.Name())
				break
			}
		}
	}
	return found
}

// edits returns the Levenshtein distance of two words.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, diagonal+cost)
		}
	}
	return row[len(b)]
}

// values completes a flag's or argument's fixed values, "value\tdescription".
func values(list ...string) cobra.CompletionFunc {
	return cobra.FixedCompletions(list, cobra.ShellCompDirectiveNoFileComp)
}

// isCompletion reports the commands that print or answer completions,
// which run without the setup of the others.
func isCompletion(cmd *cobra.Command) bool {
	for ; cmd != nil; cmd = cmd.Parent() {
		switch cmd.Name() {
		case "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		}
	}
	return false
}

// setup readies the app for a command, once: the output, the config's
// problems, and the dry run; then for the commands that use it, the
// system. A parent command's words wait for dispatch, which may run
// another command, with more options.
func (a *app) setup(cmd *cobra.Command, words []string) error {
	if a.opts.version {
		fmt.Printf("upkg %s\n", version)
		return exitError(exitOK)
	}
	if isCompletion(cmd) || (cmd.HasSubCommands() && len(words) > 0) {
		return nil
	}
	if !a.ready {
		u, err := ui.Setup(a.opts.output, a.settings, a.environ, ui.RealTerminal)
		if err != nil {
			var problem *ui.Problem
			errors.As(err, &problem)
			fmt.Fprintf(os.Stderr, "upkg: error: %s\n", problem.Message)
			return exitError(problem.Code)
		}
		a.ui = u
		for _, problem := range a.problems {
			u.Error("%v", problem)
		}
		a.runner = system.New(a.opts.dryRun)
		// Text and json are the rows alone: the commands, and what they
		// print, go to stderr.
		if u.Format != ui.Human {
			a.runner.Out = os.Stderr
		}
		if a.opts.yes {
			a.runner.Rewrite = pkgmgr.Yes
		}
		a.runner.Dim, a.runner.Command, a.runner.Reset = u.DryRunStyle()
		a.ready = true
	}
	if !cmd.HasParent() || cmd.Name() == "help" {
		return nil
	}
	if a.system == "" {
		a.ui.Error("Unsupported system: no pacman, xbps-install, apt-get, dnf, or pkg_add.")
		return exitError(exitUnsupported)
	}
	if !slices.Contains(system.Systems, a.system) {
		a.ui.Error("Unsupported system: %s", a.system)
		return exitError(exitUnsupported)
	}
	return nil
}

// Command groups, in the help.
var (
	packageGroup     = &cobra.Group{ID: "packages", Title: "Package commands:"}
	catalogGroup     = &cobra.Group{ID: "index", Title: "Groups and the index:"}
	catCommands      = &cobra.Group{ID: "commands", Title: "Commands:"}
	maintenanceGroup = &cobra.Group{ID: "maintenance", Title: "Maintenance commands:"}
)

// in puts commands in a group of the help.
func in(group *cobra.Group, cmds ...*cobra.Command) []*cobra.Command {
	for _, cmd := range cmds {
		cmd.GroupID = group.ID
	}
	return cmds
}

// hidden hides commands from the help and completion: those for scripts
// and hooks.
func hidden(cmds ...*cobra.Command) []*cobra.Command {
	for _, cmd := range cmds {
		cmd.Hidden = true
	}
	return cmds
}

// alias gives a command its short names.
func alias(cmd *cobra.Command, aliases ...string) *cobra.Command {
	cmd.Aliases = aliases
	return cmd
}

// commandTree is upkg's command line: its commands, their options, their
// help, and their completion.
func (a *app) commandTree() *cobra.Command {
	cobra.EnableCommandSorting = false
	root := &cobra.Command{Use: "upkg [OPTION...] COMMAND [ARGUMENT...]",
		Short: "One package command and package index", Long: rootHelp,
		Args: cobra.ArbitraryArgs, SilenceErrors: true, SilenceUsage: true,
		ValidArgsFunction: completeAliases,
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
		PersistentPreRunE: func(cmd *cobra.Command, words []string) error { return a.setup(cmd, words) }}
	root.RunE = func(cmd *cobra.Command, words []string) error {
		if len(words) == 0 {
			writeHelp(os.Stderr, cmd)
			return exitError(exitUsage)
		}
		return a.dispatch(cmd, words)
	}
	root.Flags().SetInterspersed(false)
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) { writeHelp(os.Stdout, cmd) })
	root.SetHelpCommand(&cobra.Command{Use: "help [COMMAND...]", Short: "Print the help of upkg or a command",
		ValidArgsFunction: completeCommands,
		RunE: func(cmd *cobra.Command, words []string) error {
			target, rest, err := cmd.Root().Find(words)
			if err != nil || len(rest) > 0 {
				return &usageError{"Unknown command: " + strings.Join(words, " "), cmd}
			}
			writeHelp(os.Stdout, target)
			return nil
		}})
	root.SetFlagErrorFunc(flagError)
	root.AddGroup(packageGroup, catalogGroup)
	root.SetHelpCommandGroupID("")
	flags := root.PersistentFlags()
	flags.BoolVarP(&a.opts.dryRun, "dry-run", "n", false,
		"Print the commands that change the system, without running them")
	flags.BoolVarP(&a.opts.yes, "yes", "y", false,
		"Answer every question yes, upkg's and the package manager's, for running unattended")
	flags.StringVarP(&a.opts.output, "output", "o", "",
		"Output `FORMAT`: human (aligned, colored tables), text (tab-separated), or json")
	flags.StringVarP(&a.opts.columns, "columns", "c", "",
		"Print these `COLUMNS`, in this order, separated by commas, such as name,version,rank")
	flags.BoolVarP(&a.opts.version, "version", "V", false, "Print upkg's version")
	root.RegisterFlagCompletionFunc("output", values(
		"human\taligned, colored tables", "text\ttab-separated fields", "json\tan array of objects"))
	root.RegisterFlagCompletionFunc("columns", a.completeColumns)
	root.AddCommand(in(packageGroup, a.packageCommands()...)...)
	root.AddCommand(hidden(a.namesCommand())...)
	root.AddCommand(in(catalogGroup, a.groupTree(), a.indexTree())...)
	root.InitDefaultHelpFlag()
	root.Flags().Lookup("help").Usage = "Print this help, or with a command, its own"
	return root
}

func (a *app) packageCommands() []*cobra.Command {
	var installedOnly, cascade bool
	var io pkgmgr.InstallOptions
	var lo listOptions
	upgrade := alias(a.command("up [-s FIELD] [repos|builds]", "Sync the package lists and upgrade everything", details{
		long: `Sync the package lists and upgrade every package: those from the repositories,
then those built here from recipes, on Arch the AUR's with yay or paru, -git
ones from their latest commits. repos upgrades only the first, builds only
the second. It first prints what it would upgrade, and asks; -s sorts that by
a field, as ls does.`,
		example: `  upkg up
  upkg up repos
  upkg -n up -s size`}, values("repos\tthe repositories' packages only",
		"builds\tthe packages built here only, such as the AUR's"), a.upgrade), "upgrade")
	prune := alias(a.command("prune [-s FIELD]", "Remove the packages nothing needs any more", details{
		long: `Remove the packages installed as dependencies that nothing needs any more. It
first prints what it would remove, and asks; -s sorts that by a field, as ls
does.`,
		example: `  upkg -n prune`}, nil, a.autoremove), "autoremove")
	remove := alias(a.command("rm [-C] [-s FIELD] PACKAGE...", "Remove packages and the dependencies they alone needed", details{
		long: `Remove packages, and the dependencies nothing else needs, after printing what
it would remove and asking; -s sorts that by a field, as ls does. With -C,
remove the packages that depend on them too; without, when other packages
depend on them, the package manager refuses, and upkg names those.` + packageNote,
		example: `  upkg rm bat
  upkg rm bat delta
  upkg -n rm -C odin`}, a.completePackages(true),
		func(args []string) int { return a.remove(args, cascade) }), "remove")
	remove.Flags().BoolVarP(&cascade, "cascade", "C", false, "Remove the packages that depend on them too")
	for _, cmd := range []*cobra.Command{upgrade, prune, remove} {
		a.sortFlag(cmd)
	}
	var asDeps, explicit bool
	mark := a.command("mark -d|-e PACKAGE...", "Mark installed packages as dependencies or explicit", details{
		long: `Mark installed packages: -d as dependencies, which prune removes once nothing
needs them; -e as explicit, installed by name.` + packageNote,
		example: `  upkg mark -d libnotify
  upkg mark -e git`}, a.completePackages(true),
		func(args []string) int { return a.mark(args, asDeps, explicit) })
	mark.Flags().BoolVarP(&asDeps, "asdeps", "d", false, "As dependencies, for prune to remove once nothing needs them")
	mark.Flags().BoolVarP(&explicit, "explicit", "e", false, "As explicit, installed by name")
	install := alias(a.command("add [-df] [-s FIELD] PACKAGE...", "Install packages", details{
		long: `Install packages, and on Arch, from the AUR with yay or paru those only the
AUR has, after printing what it would install and asking; -s sorts that by a
field, as ls does. -f reinstalls them, and builds AUR packages again, -git ones from
their latest commit. -d installs them as dependencies, not by name, so that
prune removes them once nothing needs them; those installed already keep
how they were installed.` + packageNote,
		example: `  upkg add bat delta
  upkg add -f yay
  upkg add -d libnotify`}, a.completePackages(false),
		func(args []string) int { return a.installCommand(args, io) }), "install")
	a.sortFlag(install)
	install.Flags().BoolVarP(&io.Reinstall, "force", "f", false,
		"Reinstall them, and build AUR packages again")
	install.Flags().BoolVarP(&io.AsDeps, "asdeps", "d", false,
		"Install them as dependencies, for prune to remove once nothing needs them")
	// --reinstall, its old name, works too.
	install.Flags().SetNormalizeFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		if name == "reinstall" {
			name = "force"
		}
		return pflag.NormalizedName(name)
	})

	find := alias(a.command("find [-i] TERM...", "Search the package lists", details{
		long: `Search the system's package lists, and on Arch the AUR's, for the packages
whose name or description has every term: the package named TERM first, then
the system's, then the AUR's, each highest ranked first. In human output the
most relevant come last, just above the prompt, unless UPKG_SEARCH_ORDER is
first.`,
		example: `  upkg find ripgrep
  upkg find -i font mono`}, a.completePackages(false),
		func(args []string) int { return a.searchCommand(args, installedOnly) }), "search")
	find.Flags().BoolVarP(&installedOnly, "installed", "i", false, "Installed packages only")

	list := alias(a.command("ls [-eu] [-s FIELD] [PACKAGE...]", "List installed packages", details{
		long: `List the installed packages, or those named, as find lists its results:
with their versions, repositories, sizes, ranks, and descriptions, and why
each is outdated: an update, a flag on Arch or the AUR, or a newer version
upstream. They are in name order, or with -s by a field: numbers the largest
first, and in human output, as find, the largest last. -e lists only the
packages installed by name, not as dependencies; -u only those with an
update.`,
		example: `  upkg ls
  upkg ls -e -s size
  upkg ls -u
  upkg ls bash zsh`}, a.completePackages(true),
		func(args []string) int { return a.list(args, lo) }), "list", "versions")
	list.Flags().BoolVarP(&lo.explicit, "explicit", "e", false, "Only the packages installed by name")
	list.Flags().BoolVarP(&lo.upgradable, "upgradable", "u", false, "Only the packages with an update")
	list.Flags().StringVarP(&lo.sort, "sort", "s", "name", "Sort by `FIELD`, such as size or rank; -FIELD reverses")
	list.RegisterFlagCompletionFunc("sort", values(listFields...))

	var c pkgmgr.CleanOptions
	clean := alias(a.command("clean [-a] [-k N] [-r]", "Remove downloaded packages from the package cache", details{
		long: `Remove downloaded packages from the package cache: by default the outdated
ones, on Arch all but the 3 newest versions of each; -a removes all of them.
On Arch, -k N keeps N versions, and -r removes only those of removed
packages.`,
		example: `  upkg clean
  upkg clean -k 1`}, nil,
		func(args []string) int { return a.clean(args, c) }))
	clean.Flags().BoolVarP(&c.All, "all", "a", false, "Remove every cached package")
	clean.Flags().StringVarP(&c.Keep, "keep", "k", "", "On Arch, keep `N` versions of each package")
	clean.Flags().BoolVarP(&c.Uninstalled, "removed", "r", false,
		"On Arch, remove only those of removed packages")
	clean.RegisterFlagCompletionFunc("keep", values("0", "1", "2", "3"))

	query := func(name string) func([]string) int {
		return func(args []string) int { return a.queryCommand(name, args) }
	}
	return []*cobra.Command{
		install,
		remove,
		mark,
		upgrade,
		find,
		a.command("info PACKAGE...", "Describe packages", details{
			long: `Describe packages from the package index, and on Arch the AUR's, with
their package files' details and their popularity.` + packageNote,
			example: `  upkg info ripgrep
  upkg -o json info bat`}, a.completePackages(false), query("info")),
		list,
		a.command("files PACKAGE...", "List the files of installed packages", details{
			example: `  upkg files bash`}, a.completePackages(true), query("files")),
		a.command("owner FILE...", "List the packages that own files or commands", details{
			long: `Print the installed packages that own files, or commands on PATH when a
word has no slash.`,
			example: `  upkg owner ls
  upkg owner /etc/hosts /usr/bin/vi`}, completeOwner, a.owner),
		clean,
		prune,
		a.applyCommand(),
	}
}

// sortFlag gives a command whose table ls's fields make -s, to sort it.
func (a *app) sortFlag(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&a.previewSort, "sort", "s", "", "Sort what it prints by `FIELD`, such as size or rank; -FIELD reverses")
	cmd.RegisterFlagCompletionFunc("sort", values(listFields...))
}

// packageNote is how the commands that take packages read them.
const packageNote = `

A PACKAGE is a package id, used under its name on this system; else this
system's package of that name; else an Arch package name, such as fd, or a
Repology project, used under its package name on this system, such as
fd-find on Debian; else any other name, passed on as it is.`

// namesCommand is names, for completion scripts.
func (a *app) namesCommand() *cobra.Command {
	var installed bool
	names := a.command("names [-i] [PREFIX]", "Print package names, for completion", details{
		long: `Print the names of the packages this system can install (on Arch, the AUR's
too), or with -i the installed ones, all or those starting with PREFIX.`}, nil,
		func(args []string) int { return a.names(args, installed) })
	names.Flags().BoolVarP(&installed, "installed", "i", false, "Installed packages only")
	return names
}

// applyCommand is apply, which makes this host's packages what its lists
// declare.
func (a *app) applyCommand() *cobra.Command {
	var o applyOptions
	cmd := a.command("apply [--prune] [--strict] [--refresh] [-s FIELD]",
		"Make this host's packages what its lists declare", details{
			long: `Make this host's packages what its lists declare: install what is missing,
mark declared packages installed as dependencies explicit, and report what is
installed explicitly but not declared, or with --prune remove it, with what
only it needed. It shows the plan and asks once; a second run changes nothing.

The host's file is hosts/HOST, else hosts/default, in UPKG_LISTS (by default
~/.config/upkg): a package a line, @LIST to include lists/LIST, -PACKAGE to
drop one. packages.map, beside them, says what each is called on every
system; apply adds the lines it lacks, from Repology. A name that does not
resolve here is listed, the rest applied, and the exit code is 3; --strict
changes nothing then.`,
			example: `  upkg apply -n
  upkg apply
  upkg apply --prune`}, nil,
		func(args []string) int { return a.apply(args, o) })
	cmd.Flags().BoolVar(&o.prune, "prune", false, "Remove what is installed but not declared")
	cmd.Flags().BoolVar(&o.strict, "strict", false, "Change nothing when a name does not resolve")
	cmd.Flags().BoolVar(&o.refresh, "refresh", false, "Re-resolve packages.map's lines from their projects")
	a.sortFlag(cmd)
	return cmd
}

func (a *app) groupTree() *cobra.Command {
	group := a.parent("group [COMMAND]", "List groups, or install, show, or print their packages", details{
		long: `List the groups, and their numbers of packages; or install, show, or print
the packages of groups. A group is a file of package ids, one per line, in
UPKG_GROUPS (by default ~/.config/upkg/groups).`,
		example: `  upkg group
  upkg group add base desktop`}, a.groupList)
	var column string
	packages := a.command("packages [-S SYSTEM] GROUP...", "List the package names of groups", details{
		long: `Print each package id of the groups, with its package names on this
system, or with -S another's, such as void or aur.`,
		example: `  upkg group packages base
  upkg group packages -S aur desktop`}, a.completeGroups,
		func(args []string) int { return a.group("packages", args, column) })
	packages.Flags().StringVarP(&column, "system", "S", "", "The `SYSTEM` whose names to print")
	packages.RegisterFlagCompletionFunc("system", values("arch", "aur", "void", "debian", "fedora", "openbsd"))
	sub := func(name string) func([]string) int {
		return func(args []string) int { return a.group(name, args, "") }
	}
	group.AddCommand(
		alias(a.command("add GROUP...", "Install the packages of groups", details{
			example: `  upkg group add base`}, a.completeGroups, sub("install")), "install"),
		a.command("show GROUP...", "Show the package files of groups", details{
			example: `  upkg -o human group show base`}, a.completeGroups, sub("show")),
		packages)
	return group
}

func (a *app) indexTree() *cobra.Command {
	idx := a.parent("index [COMMAND]", "Show the package index, or sync, schedule, or clean it", details{
		long: `The package index is what upkg knows of every package this system can
install: the package manager's details, popularity across systems, and the
package files' names on every system, tags, and category. upkg builds it from
those sources in /var/cache/upkg; index sync downloads them, daily when
scheduled. Alone, index prints its state.`,
		example: `  upkg index
  upkg index sync
  upkg index show bat`}, func() int { return a.indexStatus() })
	idx.AddGroup(catCommands, maintenanceGroup)
	directories := func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return nil, cobra.ShellCompDirectiveFilterDirs
	}
	jobs := values("1", "2", "4", "8", "16")

	var s updateOptions
	sync := a.command("sync [-f] [-l] [-v] [-j JOBS]", "Download the sources, and build the index", details{
		long: `Download the latest package files and popularity tables into the system's
cache, refresh the package files from this system's package manager, fill
what they miss from Repology and the git hosts, and build the index. Runs as
the cache's owner, _upkg, through doas or sudo.`,
		example: `  upkg index sync
  upkg index sync -lv`}, nil,
		func(args []string) int { return a.indexSync(args, s) })
	sync.Flags().BoolVarP(&s.force, "force", "f", false, "Download even when unchanged")
	sync.Flags().BoolVarP(&s.local, "local", "l", false, "Ask only the package manager")
	sync.Flags().BoolVarP(&s.verbose, "verbose", "v", false, "Print every package and change")
	sync.Flags().StringVarP(&s.jobs, "jobs", "j", "4", "Refresh `JOBS` packages at once, from the package manager")
	sync.RegisterFlagCompletionFunc("jobs", jobs)

	var all bool
	clean := a.command("clean [-a]", "Remove expired entries from the cache", details{
		long: `Remove the expired Repology answers from the cache, or with -a all of them,
and print what is left.`,
		example: `  upkg index clean`}, nil,
		func(args []string) int { return a.indexClean(args, all) })
	clean.Flags().BoolVarP(&all, "all", "a", false, "Remove every answer")

	var f updateOptions
	fill := a.command("fill [-f] [-j JOBS] [DIRECTORY]", "Fill the details of package files", details{
		long: `Fill the details of a directory of package files, the one that came with
upkg by default, from this system and the git hosts; see upkg(1).`,
		example: `  upkg -n index fill packages`}, directories,
		func(args []string) int { return a.indexFill(args, f) })
	fill.Flags().BoolVarP(&f.force, "force", "f", false, "Overwrite the fields that have a value")
	fill.Flags().StringVarP(&f.jobs, "jobs", "j", "8", "Fetch `JOBS` packages at once, from the network")
	fill.RegisterFlagCompletionFunc("jobs", jobs)

	var describe bool
	ids := a.command("ids [-d] [PREFIX]", "Print the package files' ids, for completion", details{
		long: `Print the package files' ids, or those starting with PREFIX; with -d, each
with its description after a tab.`}, nil,
		func(args []string) int { return a.indexIDs(args, describe) })
	ids.Flags().BoolVarP(&describe, "descriptions", "d", false, "With each description")

	idx.AddCommand(in(catCommands,
		a.command("show [ID...]", "Show the package files", details{
			example: `  upkg index show
  upkg -o human -c id,name,stars index show git ripgrep`}, a.completeIDs, a.indexShow),
		a.command("tags", "List the tags and their numbers of packages", details{
			example: `  upkg index tags
  upkg -o human index tags`}, nil, a.indexTags),
		sync,
		a.command("schedule [on|off]", "Turn the daily sync on or off", details{
			long: `Turn the daily sync on or off, with a systemd timer or else _upkg's
crontab, logging to the journal or syslog; index alone prints its state.`,
			example: `  upkg index schedule on`}, values(
			"on\tturn the daily sync on", "off\tturn the daily sync off"),
			a.indexSchedule),
		clean)...)
	idx.AddCommand(in(maintenanceGroup,
		a.command("check", "Check the package files", details{
			long: `Check the package files for bad ids, TOML errors, unknown fields, values
of the wrong type, and items of tags or groups that are not one word.`}, nil, a.indexCheck),
		fill,
		a.command("rank [DIRECTORY]", "Rank the package files by popularity", details{
			long: `Rank the package files from 0 to 100 by their installs on Arch and Debian;
see upkg(1).`}, directories, a.indexRank))...)
	idx.AddCommand(hidden(ids, a.command("update", "Build the index from the sources on this system", details{
		long: `Build the index from the sources already on this system, without the
network: pacman's hook runs it after every transaction.`}, nil, a.indexUpdate))...)
	return idx
}

// completeCommands completes help's words: the commands, and their
// subcommands.
func completeCommands(cmd *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
	parent, rest, err := cmd.Root().Find(args)
	if err != nil || len(rest) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []cobra.Completion
	for _, sub := range parent.Commands() {
		if sub.IsAvailableCommand() && strings.HasPrefix(sub.Name(), prefix) {
			names = append(names, cobra.CompletionWithDesc(sub.Name(), sub.Short))
		}
	}
	if len(names) == 0 {
		names = aliasesOf(parent, prefix)
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// completeAliases completes a command's first word to its subcommands'
// aliases; cobra completes their names.
func completeAliases(cmd *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return aliasesOf(cmd, prefix), cobra.ShellCompDirectiveNoFileComp
}

// aliasesOf returns the aliases of a command's subcommands that start with
// a prefix, when none of their names does: an old name, such as ins for
// install, still completes, and the names stay the only ones listed.
func aliasesOf(cmd *cobra.Command, prefix string) []cobra.Completion {
	var aliases []cobra.Completion
	for _, sub := range cmd.Commands() {
		if sub.Hidden {
			continue
		}
		if strings.HasPrefix(sub.Name(), prefix) {
			return nil
		}
		for _, alias := range sub.Aliases {
			if strings.HasPrefix(alias, prefix) {
				aliases = append(aliases, cobra.CompletionWithDesc(alias, sub.Short))
			}
		}
	}
	return aliases
}

// completeIDs completes package ids, with their descriptions.
func (a *app) completeIDs(_ *cobra.Command, _ []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
	var ids []cobra.Completion
	if cat := a.catalogTable(); cat != nil {
		for _, row := range cat.Rows {
			if strings.HasPrefix(row[0], prefix) {
				ids = append(ids, cobra.CompletionWithDesc(row[0], cat.Get(row, "description")))
			}
		}
	}
	return ids, cobra.ShellCompDirectiveNoFileComp
}

// completePackages completes package ids, then the system's package names:
// those it can install, or the installed ones.
func (a *app) completePackages(installed bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
		completions, _ := a.completeIDs(cmd, args, prefix)
		if a.backend() == nil {
			return completions, cobra.ShellCompDirectiveNoFileComp
		}
		all := func() []string { return a.availableWith(prefix) }
		if installed {
			all = a.backend().Installed
		}
		ids := map[string]bool{}
		for _, id := range completions {
			ids[strings.SplitN(id, "\t", 2)[0]] = true
		}
		for _, name := range all() {
			if strings.HasPrefix(name, prefix) && !ids[name] {
				completions = append(completions, name)
			}
		}
		return completions, cobra.ShellCompDirectiveNoFileComp
	}
}

func (a *app) completeGroups(_ *cobra.Command, _ []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
	var groups []cobra.Completion
	for _, name := range a.locations().GroupNames() {
		if strings.HasPrefix(name, prefix) {
			groups = append(groups, name)
		}
	}
	return groups, cobra.ShellCompDirectiveNoFileComp
}

// completeColumns completes -c's comma-separated list: the column after
// the last comma.
func (a *app) completeColumns(_ *cobra.Command, _ []string, word string) ([]cobra.Completion, cobra.ShellCompDirective) {
	done, prefix := "", word
	if i := strings.LastIndex(word, ","); i >= 0 {
		done, prefix = word[:i+1], word[i+1:]
	}
	var columns []cobra.Completion
	for _, column := range []string{"name", "version", "repository", "installed", "description",
		"arch_installs", "debian_installs", "aur_votes", "aur_popularity", "stars", "rank",
		"rank_per_loc", "outdated"} {
		if strings.HasPrefix(column, prefix) {
			columns = append(columns, done+column)
		}
	}
	return columns, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
}

// completeOwner completes a command on PATH, or a file once the word has a
// slash.
func completeOwner(_ *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	if strings.Contains(prefix, "/") {
		return nil, cobra.ShellCompDirectiveDefault
	}
	seen := map[string]bool{}
	var commands []cobra.Completion
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, prefix) && !seen[name] && !e.IsDir() {
				seen[name] = true
				commands = append(commands, name)
			}
		}
	}
	return commands, cobra.ShellCompDirectiveNoFileComp
}
