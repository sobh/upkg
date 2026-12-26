package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/ui"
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
	for _, test := range []struct {
		cmd    *cobra.Command
		prefix string
		want   string
	}{
		{root, "", ""}, {root, "up", ""}, {root, "r", ""}, {root, "h", ""},
		{root, "ins", "install"}, {root, "se", "search"}, {root, "ver", "versions"},
		{root, "pru", ""}, {root, "autore", "autoremove"}, {root, "re", "remove"}, {root, "li", "list"},
		{root, "na", ""}, {root, "x", ""},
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
		"instal": "add", "searxh": "find", "removr": "rm", "fimd": "find", "lst": "ls", "indxe": "index", "x": "",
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
		if numeric := sortRows(r, test.key, false); names(r) != test.want || numeric != test.numeric {
			t.Errorf("key %d: %s (numeric %v), want %s (%v)", test.key, names(r), numeric, test.want, test.numeric)
		}
	}
	// A field with text sorts as text.
	r := [][]string{{"b", "extra"}, {"a", "core"}, {"c", "1"}}
	if sortRows(r, 1, false) || names(r) != "c a b" {
		t.Errorf("text: %s", names(r))
	}
}

// The summary is pacman's: what to download, what is installed, and the
// net change; or what a removal frees; the packages built here, without a
// size, are left out and counted.
func TestSizesSummary(t *testing.T) {
	for _, test := range []struct {
		s    sizes
		want string
	}{
		{sizes{download: 20 << 20, installed: 82 << 20}, "Download 20.00 MiB, installed 82.00 MiB."},
		{sizes{installed: 82 << 20, replaced: 80 << 20}, "Installed 82.00 MiB, net +2.00 MiB."},
		{sizes{installed: 1 << 20, replaced: 3 << 20}, "Installed 1.00 MiB, net -2.00 MiB."},
		{sizes{installed: 7 << 20, removal: true}, "Frees 7.00 MiB."},
		{sizes{installed: 1 << 10, unknown: 2}, "Installed 1.00 KiB (2 packages without a size, such as those built here)."},
		{sizes{unknown: 1}, "No size known for the 1 package, such as those built here."},
	} {
		if got := test.s.summary(); got != test.want {
			t.Errorf("%+v: %q, want %q", test.s, got, test.want)
		}
	}
	var s sizes
	if s.add([]string{"spleen-font", "2.2.0-1", "aur", ""}, "") || s.unknown != 1 {
		t.Error("an AUR package without a size counted")
	}
	if !s.add([]string{"base", "3-4", "core", ""}, "") || s.unknown != 1 {
		t.Error("a meta package's empty size is not 0")
	}
}

// The totals' table: what there is to say, a row each.
func TestSizesTable(t *testing.T) {
	for _, test := range []struct {
		s    sizes
		n    int
		want string
	}{
		{sizes{download: 20 << 20, installed: 82 << 20}, 4, "totals=Totals Packages=4 Download=20.00 MiB Installed=82.00 MiB"},
		{sizes{installed: 82 << 20, replaced: 80 << 20, unknown: 2}, 9, "totals=Totals Packages=9 Installed=82.00 MiB Net Upgrade Size=+2.00 MiB No Size=2, built here"},
		{sizes{installed: 7 << 20, removal: true}, 1, "totals=Totals Packages=1 Frees=7.00 MiB"},
		{sizes{unknown: 3}, 3, "totals=Totals Packages=3 No Size=3, built here"},
	} {
		table := test.s.table(test.n)
		var got []string
		for i, field := range table.Fields {
			got = append(got, field+"="+table.Rows[0][i])
		}
		if strings.Join(got, " ") != test.want {
			t.Errorf("%+v: %s, want %s", test.s, strings.Join(got, " "), test.want)
		}
	}
}

// A - before the field reverses the order: text and numbers, in text and in
// human output, where numbers otherwise go largest last; a package without
// a size, git, stays at the end away from the prompt; a field's start
// still names it.
func TestSortReverse(t *testing.T) {
	rows := func() [][]string {
		r := make([][]string, 4)
		for i, name := range []string{"bat", "zsh", "acl", "git"} {
			r[i] = make([]string, len(listFields))
			r[i][0] = name
		}
		size := slices.Index(listFields, "size")
		r[0][size], r[1][size], r[2][size] = "2", "3", "1"
		return r
	}
	names := func(rows [][]string) string {
		var out []string
		for _, row := range rows {
			out = append(out, row[0])
		}
		return strings.Join(out, " ")
	}
	for _, test := range []struct {
		format, field, want string
	}{
		{ui.Text, "name", "acl bat git zsh"},
		{ui.Text, "-name", "zsh git bat acl"},
		{ui.Text, "size", "zsh bat acl git"},
		{ui.Text, "-size", "acl bat zsh git"},
		{ui.Human, "size", "git acl bat zsh"},
		{ui.Human, "-size", "zsh bat acl git"},
		{ui.Human, "-si", "zsh bat acl git"},
	} {
		a := &app{ui: &ui.UI{Format: test.format, SearchOrder: "last"}}
		field := test.field
		if _, bad := a.badSort(&field); bad {
			t.Fatalf("%s: bad", test.field)
		}
		r := rows()
		if a.sortBy(r, field); names(r) != test.want {
			t.Errorf("%s %s: %s, want %s", test.format, test.field, names(r), test.want)
		}
	}
}

// --outdated keeps by the version's state: none, installed with nothing to
// update; update; flagged, installed or not.
func TestKeepOutdated(t *testing.T) {
	fields := []string{"name", "installed", "outdated"}
	rows := func() [][]string {
		return [][]string{
			{"current", "yes", ""}, {"absent", "no", ""}, {"update", "yes", "update"},
			{"both", "yes", "flagged,update"}, {"flagged", "no", "flagged"},
		}
	}
	for states, want := range map[string]string{
		"none": "current", "update": "update both", "flagged": "both flagged",
		"none,flagged": "current both flagged",
	} {
		set := map[string]bool{}
		for _, s := range strings.Split(states, ",") {
			set[s] = true
		}
		var got []string
		for _, row := range keepOutdated(fields, rows(), set) {
			got = append(got, row[0])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %s", states, got, want)
		}
	}
	if got := keepOutdated(fields, rows(), nil); len(got) != 5 {
		t.Errorf("no states: %d rows", len(got))
	}
}

// worth is rank ÷ log₂(size in KiB), one decimal; under 2 KiB as 2; empty
// without a rank or a size.
func TestWorth(t *testing.T) {
	for _, c := range []struct{ rank, size, want string }{
		{"83", "5924925", "6.6"}, {"90", "20480", "20.8"}, {"50", "512", "50.0"},
		{"", "5924925", ""}, {"83", "", ""}, {"83", "0", ""},
	} {
		if got := worthOf(c.rank, c.size); got != c.want {
			t.Errorf("rank %q, size %q: %q, want %q", c.rank, c.size, got, c.want)
		}
	}
}

// info's fields: columns.info's, else infoColumns, in human output; -c's
// in any; the name first, wherever the list has it; every field in text.
func TestInfoColumns(t *testing.T) {
	a := &app{settings: config.Settings{"columns.info": "size,name,url"}, ui: &ui.UI{Format: ui.Human}}
	if got := a.infoColumns(); got != "name,size,url" {
		t.Errorf("columns.info: %q", got)
	}
	a.settings = config.Settings{}
	if got := a.infoColumns(); !strings.HasPrefix(got, "name,description,url,source,size,origin,") {
		t.Errorf("default: %q", got)
	}
	a.opts.columns = "rank"
	if got := a.infoColumns(); got != "name,rank" {
		t.Errorf("-c: %q", got)
	}
	a.opts.columns, a.ui.Format = "", ui.Text
	if got := a.infoColumns(); got != "" {
		t.Errorf("text: %q", got)
	}
}

// A package without a size, as the AUR's, takes its installed record's;
// one not installed, or that has one, keeps its own.
func TestFillSizes(t *testing.T) {
	fields := []string{"name", "installed", "size"}
	rows := [][]string{{"yay", "yes", ""}, {"akp", "no", ""}, {"fzf", "yes", "100"}}
	var asked []string
	fillSizes(fields, rows, func(names []string) pkgmgr.Records {
		asked = names
		return pkgmgr.Records{{"yay", "12.5.7-1", "aur", "9902031"}}
	})
	if rows[0][2] != "9902031" || rows[1][2] != "" || rows[2][2] != "100" || strings.Join(asked, " ") != "yay" {
		t.Errorf("rows %v, asked %v", rows, asked)
	}
}
