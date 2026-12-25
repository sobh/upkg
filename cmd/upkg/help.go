package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// rootHelp is what upkg -h says first.
const rootHelp = `One package command for Arch Linux (with the AUR), Void Linux, Debian and
its derivatives, Fedora and its relatives, and OpenBSD; with lists that
declare each host's packages, and a package index of what this system can
install, and how popular it is.`

// helpFooter is the end of upkg -h.
const helpFooter = `A command's own options and examples: upkg help COMMAND, or upkg COMMAND -h.
Everything: man upkg; the settings: man upkg-config; the lists: man upkg-lists.`

// writeHelp writes a command's help: its usage, what it does, its
// subcommands, its options, and examples.
func writeHelp(w io.Writer, cmd *cobra.Command) {
	fmt.Fprintf(w, "Usage:\n  %s\n", useLine(cmd))
	if len(cmd.Aliases) > 0 {
		fmt.Fprintf(w, "Aliases: %s\n", strings.Join(cmd.Aliases, ", "))
	}
	about := cmd.Long
	if about == "" {
		about = cmd.Short + "."
	}
	fmt.Fprintf(w, "\n%s\n", about)
	writeCommands(w, cmd)
	usage := optionUsage(cmd.NonInheritedFlags(), nil)
	if !cmd.HasParent() {
		usage = optionUsage(cmd.PersistentFlags(), cmd.Flags().Lookup("help"))
	}
	if usage != "" {
		fmt.Fprintf(w, "\nOptions:\n%s", usage)
	}
	if cmd.Example != "" {
		fmt.Fprintf(w, "\nExamples:\n%s\n", cmd.Example)
	}
	if !cmd.HasParent() {
		fmt.Fprintf(w, "\n%s\n", helpFooter)
	}
}

// writeCommands writes a command's subcommands, in their groups.
func writeCommands(w io.Writer, cmd *cobra.Command) {
	width := 0
	for _, sub := range cmd.Commands() {
		if sub.IsAvailableCommand() {
			width = max(width, len(sub.Name()))
		}
	}
	section := func(title, group string) {
		var lines []string
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() && sub.GroupID == group && sub.Name() != "help" {
				lines = append(lines, fmt.Sprintf("  %-*s  %s", width, sub.Name(), sub.Short))
			}
		}
		if len(lines) > 0 {
			fmt.Fprintf(w, "\n%s\n%s\n", title, strings.Join(lines, "\n"))
		}
	}
	for _, group := range cmd.Groups() {
		section(group.Title, group.ID)
	}
	section("Commands:", "")
}

// optionUsage returns the usage of a set of options, and of one more, without
// -h, which every command has.
func optionUsage(flags *pflag.FlagSet, more *pflag.Flag) string {
	shown := pflag.NewFlagSet("", pflag.ContinueOnError)
	flags.SortFlags = false
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Name != "help" {
			shown.AddFlag(f)
		}
	})
	if more != nil {
		shown.AddFlag(more)
	}
	shown.SortFlags = false
	return shown.FlagUsagesWrapped(80)
}
