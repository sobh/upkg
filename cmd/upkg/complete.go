package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// isCompletion reports the arguments cobra answers: upkg completion SHELL,
// which prints a shell's completion script, and the scripts' __complete.
func isCompletion(args []string) bool {
	return len(args) > 0 &&
		(args[0] == "completion" || args[0] == cobra.ShellCompRequestCmd ||
			args[0] == cobra.ShellCompNoDescRequestCmd)
}

// complete answers completion requests. Its commands describe upkg's
// command line for the shells; upkg's own parser runs the commands.
func (a *app) complete(args []string) int {
	cobra.EnablePrefixMatching = true
	root := a.completionTree()
	root.SetArgs(args)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	if root.Execute() != nil {
		return exitUsage
	}
	return exitOK
}

// command returns a command for the tree: a name with its arguments'
// completion, and a description.
func command(use, short string, args cobra.CompletionFunc) *cobra.Command {
	if args == nil {
		args = cobra.NoFileCompletions
	}
	return &cobra.Command{Use: use, Short: short, ValidArgsFunction: args,
		Run: func(*cobra.Command, []string) {}}
}

// values completes a flag's or argument's fixed values, "value\tdescription".
func values(list ...string) cobra.CompletionFunc {
	return cobra.FixedCompletions(list, cobra.ShellCompDirectiveNoFileComp)
}

func (a *app) completionTree() *cobra.Command {
	root := &cobra.Command{Use: "upkg", Short: "One package command and package catalog",
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true}}
	flags := root.PersistentFlags()
	flags.BoolP("version", "V", false, "print upkg's version")
	flags.BoolP("dry-run", "n", false, "dry run: print the commands that change the system")
	flags.StringP("output", "o", "", "output format")
	flags.StringP("columns", "c", "", "columns to print")
	root.RegisterFlagCompletionFunc("output", values(
		"human\taligned, colored tables", "text\ttab-separated fields", "json\tan array of objects"))
	root.RegisterFlagCompletionFunc("columns", a.completeColumns)

	install := command("install", "install packages", a.completePackages(false))
	install.Flags().BoolP("force", "f", false, "reinstall, and build AUR packages again")
	search := command("search", "search the package lists", a.completePackages(false))
	search.Flags().BoolP("installed", "i", false, "installed packages only")
	names := command("names", "print package names, for completion", nil)
	names.Flags().BoolP("installed", "i", false, "installed packages only")
	prune := command("prune", "remove downloaded packages from the package cache", nil)
	prune.Flags().BoolP("all", "a", false, "remove every cached package")
	prune.Flags().StringP("keep", "k", "", "on Arch, versions of each package to keep")
	prune.Flags().BoolP("uninstalled", "u", false, "on Arch, remove only uninstalled packages")
	prune.RegisterFlagCompletionFunc("keep", values("0", "1", "2", "3"))
	root.AddCommand(install,
		command("remove", "remove packages and their unneeded dependencies", a.completePackages(true)),
		command("upgrade", "sync the package lists and upgrade everything", nil),
		search,
		command("info", "describe packages", a.completePackages(false)),
		command("files", "list the files of installed packages", a.completePackages(true)),
		command("owner", "print the package that owns a file or command", completeOwner),
		command("versions", "print the versions of installed packages", a.completePackages(true)),
		names, prune,
		command("autoremove", "remove dependencies nothing needs any more", nil),
		a.groupTree(), a.catalogTree())
	return root
}

func (a *app) groupTree() *cobra.Command {
	group := command("group", "list, show, or install groups", nil)
	packages := command("packages", "print the package names of groups", a.completeGroups)
	packages.Flags().StringP("system", "s", "", "the column to print")
	packages.RegisterFlagCompletionFunc("system", values("arch", "aur", "void", "debian", "fedora", "openbsd"))
	group.AddCommand(packages,
		command("install", "install the packages of groups", a.completeGroups),
		command("show", "print the catalog rows of groups", a.completeGroups))
	return group
}

func (a *app) catalogTree() *cobra.Command {
	cat := command("catalog", "show, search, check, update, sync, or clean the catalog", nil)
	ids := command("ids", "print the ids", nil)
	ids.Flags().BoolP("descriptions", "d", false, "with each description")
	directories := func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return nil, cobra.ShellCompDirectiveFilterDirs
	}
	jobs := values("1", "2", "4", "8", "16")
	update := command("update", "fill the details of a directory of package files", directories)
	update.Flags().BoolP("force", "f", false, "overwrite fields that have a value")
	update.Flags().StringP("jobs", "j", "", "packages to fetch at once")
	update.RegisterFlagCompletionFunc("jobs", jobs)
	sync := command("sync", "download the latest catalog and refresh it from this system", nil)
	sync.Flags().BoolP("force", "f", false, "download even when unchanged")
	sync.Flags().BoolP("lookups", "l", false, "ask only the package manager")
	sync.Flags().BoolP("verbose", "v", false, "print every package and change")
	sync.Flags().StringP("jobs", "j", "", "packages to refresh at once")
	sync.RegisterFlagCompletionFunc("jobs", jobs)
	clean := command("clean", "remove expired entries from the cache", nil)
	clean.Flags().BoolP("all", "a", false, "remove the whole cache")
	cat.AddCommand(
		command("show", "print catalog rows", a.completeIDs),
		command("search", "print the ids matching a term", nil),
		ids,
		command("check", "check the package files", nil),
		update,
		command("rank", "rank the package files by popularity across systems", directories),
		sync,
		command("schedule", "turn the daily sync on or off, or print its state", values(
			"on\tturn the daily sync on", "off\tturn the daily sync off", "status\tprint its state")),
		clean,
		command("snapshot", "write pacman's package lists to the cache, on Arch", nil))
	return cat
}

// completeIDs completes catalog ids, with their descriptions.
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

// completePackages completes catalog ids, then the system's package names:
// those it can install, or the installed ones.
func (a *app) completePackages(installed bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
		completions, _ := a.completeIDs(cmd, args, prefix)
		if a.backend() == nil {
			return completions, cobra.ShellCompDirectiveNoFileComp
		}
		all := a.backend().Available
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
