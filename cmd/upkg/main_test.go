package main

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// The global options combine, and take their values joined or apart.
func TestOptions(t *testing.T) {
	for _, c := range []struct {
		args []string
		want options
		rest string
	}{
		{[]string{"-n", "find", "x"}, options{dryRun: true}, "x"},
		{[]string{"-ojson", "-c", "name,rank", "find"}, options{output: "json", columns: "name,rank"}, ""},
		{[]string{"-no", "text", "info", "x"}, options{dryRun: true, output: "text"}, "x"},
		{[]string{"find", "-n", "--", "-x"}, options{dryRun: true}, "-x"},
	} {
		a := &app{}
		var got []string
		root := a.commandTree()
		root.PersistentPreRunE = nil
		for _, cmd := range root.Commands() {
			cmd.RunE = func(_ *cobra.Command, args []string) error { got = args; return nil }
		}
		root.SetArgs(c.args)
		err := root.Execute()
		joined := strings.Join(got, " ")
		if err != nil || a.opts != c.want || joined != c.rest {
			t.Errorf("%q: %+v, %q, %v", c.args, a.opts, joined, err)
		}
	}
}

// The long names and the old ones are aliases of the short names.
func TestAliases(t *testing.T) {
	root := (&app{}).commandTree()
	for words, want := range map[string]string{
		"install": "upkg add", "remove": "upkg rm", "upgrade": "upkg up", "search": "upkg find",
		"list": "upkg ls", "versions": "upkg ls", "prune": "upkg clean", "autoremove": "upkg autorm",
		"catalog search": "upkg catalog find", "catalog update": "upkg catalog fill",
		"group install": "upkg group add",
	} {
		cmd, _, err := root.Find(strings.Fields(words))
		if err != nil || cmd.CommandPath() != want {
			t.Errorf("%s: %s, %v; want %s", words, cmd.CommandPath(), err, want)
		}
	}
}

// Every command in the help has examples, but the maintainers'.
func TestCommandsHaveExamples(t *testing.T) {
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			if !sub.IsAvailableCommand() || sub.Name() == "help" || sub.GroupID == "maintenance" {
				continue
			}
			if sub.Example == "" {
				t.Errorf("%s has no examples", sub.CommandPath())
			}
			walk(sub)
		}
	}
	walk((&app{}).commandTree())
}

func TestSuggest(t *testing.T) {
	root := (&app{}).commandTree()
	for word, want := range map[string]string{
		"instal": "add", "searxh": "find", "removr": "rm", "fimd": "find", "lst": "ls", "catalgo": "catalog", "x": "",
	} {
		if got := strings.Join(suggest(root, word), " "); got != want {
			t.Errorf("suggest(%q) = %q; want %q", word, got, want)
		}
	}
}
