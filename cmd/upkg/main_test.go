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
		"list": "upkg ls", "versions": "upkg ls", "autoremove": "upkg prune",
		"catalog search": "upkg catalog find", "catalog update": "upkg catalog fill",
		"group install": "upkg group add",
	} {
		cmd, _, err := root.Find(strings.Fields(words))
		if err != nil || cmd.CommandPath() != want {
			t.Errorf("%s: %s, %v; want %s", words, cmd.CommandPath(), err, want)
		}
	}
}

// A word completes to the aliases only when no command's name starts it.
func TestCompleteAliases(t *testing.T) {
	root := (&app{}).commandTree()
	group, _, _ := root.Find([]string{"group"})
	catalog, _, _ := root.Find([]string{"catalog"})
	for _, test := range []struct {
		cmd    *cobra.Command
		prefix string
		want   string
	}{
		{root, "", ""}, {root, "up", ""}, {root, "r", ""}, {root, "h", ""},
		{root, "ins", "install"}, {root, "se", "search"}, {root, "ver", "versions"},
		{root, "pru", ""}, {root, "autore", "autoremove"}, {root, "re", "remove"}, {root, "li", "list"},
		{root, "na", ""}, {root, "x", ""},
		{group, "i", "install"}, {group, "a", ""},
		{catalog, "u", "update"}, {catalog, "se", "search"}, {catalog, "s", ""},
	} {
		var got []string
		for _, completion := range aliasesOf(test.cmd, test.prefix) {
			got = append(got, strings.SplitN(completion, "\t", 2)[0])
		}
		if strings.Join(got, " ") != test.want {
			t.Errorf("%s %q: %q; want %q", test.cmd.Name(), test.prefix, got, test.want)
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

// ls sorts by name, or by a field: numbers the largest first, and the
// empty last; text by its value; ties by name.
func TestSortRows(t *testing.T) {
	rows := func() [][]string {
		return [][]string{
			{"zsh", "7276134", "79.79%"}, {"bat", "", "5%"}, {"acl", "356515", "79.79%"}, {"git", "35169239", ""},
		}
	}
	names := func(rows [][]string) string {
		var out []string
		for _, row := range rows {
			out = append(out, row[0])
		}
		return strings.Join(out, " ")
	}
	for _, test := range []struct {
		key     int
		want    string
		numeric bool
	}{
		{0, "acl bat git zsh", false},
		{1, "git zsh acl bat", true},
		{2, "acl zsh bat git", true},
	} {
		r := rows()
		if numeric := sortRows(r, test.key); names(r) != test.want || numeric != test.numeric {
			t.Errorf("key %d: %s (numeric %v), want %s (%v)", test.key, names(r), numeric, test.want, test.numeric)
		}
	}
	// A field with text sorts as text.
	r := [][]string{{"b", "extra"}, {"a", "core"}, {"c", "1"}}
	if sortRows(r, 1) || names(r) != "c a b" {
		t.Errorf("text: %s", names(r))
	}
}
