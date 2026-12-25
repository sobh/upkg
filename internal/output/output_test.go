package output

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

var escapes = regexp.MustCompile("\x1b\\[[0-9;]*m|\x1b\\]8;;[^\x1b]*\x1b\\\\")

// widths returns the display widths of a rendering's lines, escapes
// removed.
func widths(text string) map[int]bool {
	seen := map[int]bool{}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line != "" {
			seen[Width(escapes.ReplaceAllString(line, ""))] = true
		}
	}
	return seen
}

func sample() Table {
	return Table{
		Fields: []string{"name", "version", "repository", "installed", "description", "loc", "_url", "_outdated"},
		Rows: [][]string{
			{"ripgrep", "16.0.0-1", "extra", "yes", "A search tool that combines the usability of ag with the raw speed of grep", "56854", "https://github.com/BurntSushi/ripgrep", ""},
			{"priestess-arknights", "0.7.8-1", "aur", "no", "桌面伴侣普瑞赛斯 (Priestess) — 基于 Claude Code / Codex CLI 后端的 Electron 托盘应用", "", "", ""},
			{"ripgrep-git", "15.1.0.r4.57c190d5-1", "aur", "no", "A search tool", "", "", "flagged"},
		},
	}
}

func style() Style {
	return Style{
		Box: true, Unicode: true, Width: 80,
		Colors: map[string]string{"name": "1;35", "version": "36", "installed": "32"},
		Head:   "1;34", Key: "1;34", Zebra: "48;5;236",
		Labels: map[string]string{"repository": "REPO", "installed": "INS"},
		Links:  true,
	}
}

func TestWidth(t *testing.T) {
	for text, want := range map[string]int{
		"ripgrep": 7, "桌面": 4, "é": 1, "é": 1, "🐹": 2, "ｆｕｌｌ": 8,
	} {
		if got := Width(text); got != want {
			t.Errorf("Width(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestWrap(t *testing.T) {
	got := Wrap("A search tool that combines", 12)
	want := []string{"A search", "tool that", "combines"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Wrap = %q, want %q", got, want)
	}
	for _, line := range Wrap("桌面伴侣普瑞赛斯", 5) {
		if Width(line) > 5 {
			t.Errorf("line %q is %d wide", line, Width(line))
		}
	}
	// A combining accent stays with its letter, and with a wide character
	// cut alone.
	if got := Wrap("e\u0301e\u0301 x", 1); strings.Join(got, "|") != "e\u0301|e\u0301|x" {
		t.Errorf("Wrap of combining marks = %q", got)
	}
	if got := Wrap("桌\u0301面", 1); strings.Join(got, "|") != "桌\u0301|面" {
		t.Errorf("Wrap of a wide character with a mark = %q", got)
	}
	if got := Wrap("", 5); len(got) != 1 || got[0] != "" {
		t.Errorf("Wrap(\"\") = %q", got)
	}
}

func TestReadable(t *testing.T) {
	for _, c := range []struct{ field, value, want string }{
		{"loc", "56854", "56.9k"}, {"loc", "99999", "100k"}, {"loc", "999", "999"},
		{"stars", "1234567", "1.2M"}, {"loc", "", ""},
		{"version", "15.1.0.r4.57c190d5-1", "15.1.0.r4-1"},
		{"version", "0.10.10.462.g0f10fb9-1", "0.10.10.462-1"},
		{"version", "2.20261219.1-1", "2.20261219.1-1"},
		{"version", "1.2.3.abcdef-1", "1.2.3.abcdef-1"},
		{"description", "56854", "56854"},
		{"size", "7245660", "6.91 MiB"}, {"size", "0", "0 B"}, {"size", "512", "512 B"},
		{"size", "4739", "4.63 KiB"}, {"size", "1288490189", "1.20 GiB"}, {"size", "", ""},
		{"size", "6.91 MiB", "6.91 MiB"},
	} {
		if got := Readable(c.field, c.value); got != c.want {
			t.Errorf("Readable(%s, %q) = %q, want %q", c.field, c.value, got, c.want)
		}
	}
}

func TestSelect(t *testing.T) {
	selected, unknown := Select(sample(), []string{"version", "name", "bogus"})
	if strings.Join(selected.Fields, ",") != "version,name,_url,_outdated" {
		t.Errorf("fields = %v", selected.Fields)
	}
	if len(unknown) != 1 || unknown[0] != "bogus" {
		t.Errorf("unknown = %v", unknown)
	}
	if selected.Rows[0][1] != "ripgrep" {
		t.Errorf("row = %v", selected.Rows[0])
	}
}

func TestText(t *testing.T) {
	var out bytes.Buffer
	if err := Text(&out, sample()); err != nil {
		t.Fatal(err)
	}
	first := strings.Split(out.String(), "\n")[0]
	if first != "ripgrep\t16.0.0-1\textra\tyes\tA search tool that combines the usability of ag with the raw speed of grep\t56854" {
		t.Errorf("first line = %q", first)
	}
}

func TestJSON(t *testing.T) {
	var out bytes.Buffer
	table := Table{Fields: []string{"name", "_url"}, Rows: [][]string{{"a\"b", "x"}}}
	if err := JSON(&out, table); err != nil {
		t.Fatal(err)
	}
	want := "[\n  {\n    \"name\": \"a\\\"b\"\n  }\n]\n"
	if out.String() != want {
		t.Errorf("json = %q, want %q", out.String(), want)
	}
	out.Reset()
	JSON(&out, Table{Fields: []string{"name"}})
	if out.String() != "[]\n" {
		t.Errorf("empty json = %q", out.String())
	}
}

func TestHumanAligned(t *testing.T) {
	for _, box := range []bool{true, false} {
		for _, width := range []int{60, 80, 120} {
			s := style()
			s.Box, s.Width = box, width
			var out bytes.Buffer
			if err := Human(&out, sample(), s); err != nil {
				t.Fatal(err)
			}
			seen := widths(out.String())
			if box && len(seen) != 1 {
				t.Errorf("box at %d: line widths %v\n%s", width, seen, out.String())
			}
			for w := range seen {
				if w > width {
					t.Errorf("box=%v at %d: a line is %d wide", box, width, w)
				}
			}
		}
	}
}

func TestHumanDetails(t *testing.T) {
	var out bytes.Buffer
	s := style()
	if err := Human(&out, sample(), s); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"REPO", "INS", // labels
		"\x1b]8;;https://github.com/BurntSushi/ripgrep\x1b\\", // a link
		"\x1b[31m15.1.0.r4-1", // out of date, red, without its commit
		"56.9k",               // readable
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "_url") || strings.Contains(text, "flagged") {
		t.Errorf("hidden fields shown:\n%s", text)
	}
}

func TestHumanHeaderBorders(t *testing.T) {
	var out bytes.Buffer
	Human(&out, sample(), style())
	header := strings.Split(out.String(), "\n")[1]
	// The borders between header cells are outside its style.
	if !strings.Contains(header, "\x1b[0m │ \x1b[1;34m") {
		t.Errorf("header = %q", header)
	}
}

func TestHumanBottomHeader(t *testing.T) {
	for _, box := range []bool{true, false} {
		var out bytes.Buffer
		s := style()
		s.Box = box
		Human(&out, sample(), s)
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if got := strings.Count(out.String(), "NAME"); got != 2 {
			t.Errorf("box %v: %d headers, want 2", box, got)
		}
		last := lines[len(lines)-1]
		if box {
			last = lines[len(lines)-2]
		}
		if !strings.Contains(last, "NAME") {
			t.Errorf("box %v: header not at the bottom:\n%s", box, out.String())
		}
	}
}

func TestDetailsAligned(t *testing.T) {
	table := Table{
		Fields: []string{"name", "version", "description", "url", "_outdated"},
		Rows: [][]string{
			{"tmux", "3.8_a-1", "Terminal Multiplexer", "https://github.com/tmux/tmux", "upstream"},
			{"priestess-arknights", "0.7.8-1", "桌面伴侣普瑞赛斯 (Priestess) — 基于 Claude Code / Codex CLI 后端的 Electron 托盘应用", "", ""},
		},
	}
	var out bytes.Buffer
	s := style()
	s.Width = 70
	if err := Details(&out, table, s); err != nil {
		t.Fatal(err)
	}
	if seen := widths(out.String()); len(seen) != 1 {
		t.Errorf("line widths %v\n%s", seen, out.String())
	}
	if !strings.Contains(out.String(), "\x1b[31m3.8_a-1") {
		t.Errorf("out-of-date version not red:\n%s", out.String())
	}
}

// Details shade every other field, as Human every other row.
func TestDetailsZebra(t *testing.T) {
	table := Table{Fields: []string{"name", "version", "repository", "size"},
		Rows: [][]string{{"bat", "0.27.0-1", "extra", "7245660"}}}
	for _, box := range []bool{true, false} {
		var out bytes.Buffer
		if err := Details(&out, table, Style{Box: box, Unicode: true, Colors: map[string]string{}, Zebra: "7"}); err != nil {
			t.Fatal(err)
		}
		var shaded []string
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.Contains(line, "\x1b[7m") {
				shaded = append(shaded, strings.Fields(strings.NewReplacer("│", " ", "\x1b[7m", " ", "\x1b[0m", " ").Replace(line))[0])
			}
		}
		if strings.Join(shaded, " ") != "Repository" {
			t.Errorf("box %v: shaded %v", box, shaded)
		}
	}
}

// A change by sign is colored as it grows or shrinks, unless its field has
// a color of its own.
func TestPaintSigned(t *testing.T) {
	s := Style{Colors: map[string]string{"grows": "31", "shrinks": "32", "version": "36"}}
	for _, test := range []struct{ field, value, want string }{
		{"Net", "+2.00 MiB", "\x1b[31m+2.00 MiB" + resetFore},
		{"Net", "-2.00 MiB", "\x1b[32m-2.00 MiB" + resetFore},
		{"Net", "-x", "-x"},
		{"version", "-1", "\x1b[36m-1" + resetFore},
	} {
		if got := s.paint(test.field, test.value, test.value); got != test.want {
			t.Errorf("paint(%s, %s) = %q; want %q", test.field, test.value, got, test.want)
		}
	}
}

// The header is repeated at the bottom only over Footer rows.
func TestFooter(t *testing.T) {
	table := Table{Fields: []string{"name"}, Rows: [][]string{{"a"}, {"b"}, {"c"}}}
	for footer, want := range map[int]int{2: 2, 3: 1, 4: 1, 0: 2} {
		var out bytes.Buffer
		if err := Human(&out, table, Style{Footer: footer}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(out.String(), "NAME"); got != want {
			t.Errorf("footer %d: %d headers:\n%s", footer, got, out.String())
		}
	}
}

// A value's own color wins over its field's.
func TestPaintByValue(t *testing.T) {
	s := Style{Colors: map[string]string{"action": "33", "action.install": "32"}}
	if got := s.paint("action", "install", "install"); got != "\x1b[32minstall"+resetFore {
		t.Errorf("install: %q", got)
	}
	if got := s.paint("action", "drift", "drift"); got != "\x1b[33mdrift"+resetFore {
		t.Errorf("drift: %q", got)
	}
}

// Icons go before values, by field.value, else field; an out-of-date
// version takes outdated's; columns make room for them.
func TestIcons(t *testing.T) {
	table := Table{Fields: []string{"name", "version", "installed", "_outdated"}, Rows: [][]string{
		{"bat", "1.0", "yes", ""}, {"fd", "2.0", "no", "update"},
	}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true, Icons: map[string]string{"installed.yes": "✓", "installed": "·", "outdated": "↑"}})
	out := b.String()
	for _, want := range []string{"✓ yes", "· no", "↑ 2.0"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "↑ 1.0") {
		t.Errorf("an up-to-date version marked:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if Width(line) != Width(strings.SplitN(out, "\n", 2)[0]) {
			t.Errorf("rows of different widths:\n%s", out)
			break
		}
	}
}

// A heatmap paints a value by its place among the column's different
// values: the lowest and highest at the ends, equal values alike, non-numbers and changes not, nor a column of one value.
func TestHeat(t *testing.T) {
	table := Table{Fields: []string{"name", "size", "arch_installs", "rank"}, Rows: [][]string{
		{"a", "100", "1.5%", "7"}, {"b", "900000", "58.07%", "7"}, {"c", "100", "", "7"},
		{"d", "5000", "3.75%", "7"}, {"e", "+2.00 MiB", "0.5%", "7"},
	}}
	ramp := []string{"L", "1", "2", "3", "H"}
	s := Style{Colors: map[string]string{}, Heat: map[string][]string{"size": ramp, "arch_installs": ramp, "rank": ramp}}
	got := s.heat(table)
	want := [][]string{
		{"", "L", "1", ""}, {"", "H", "H", ""}, {"", "L", "", ""}, {"", "2", "3", ""}, {"", "", "L", ""},
	}
	for r := range want {
		if strings.Join(got[r], ",") != strings.Join(want[r], ",") {
			t.Errorf("row %d: %q, want %q", r, got[r], want[r])
		}
	}
	var b strings.Builder
	s.Heat = map[string][]string{"size": {"32", "31"}}
	Human(&b, Table{Fields: []string{"name", "size"}, Rows: [][]string{{"a", "1"}, {"b", "2048"}}}, s)
	if out := b.String(); !strings.Contains(out, "\x1b[32m1   B") || !strings.Contains(out, "\x1b[31m2.00 KiB") {
		t.Errorf("no heat in:\n%q", out)
	}
	if (Style{Heat: s.Heat}).heat(table) != nil {
		t.Error("a heatmap without colors")
	}
}

// header.FIELD goes beside the header's label, alone where the column's
// cells are; without icons, the label.
func TestHeaderIcons(t *testing.T) {
	table := Table{Fields: []string{"name", "installed"}, Rows: [][]string{{"bat", "yes"}}}
	for _, c := range []struct {
		icons map[string]string
		alone bool
		want  string
	}{
		{map[string]string{"header.installed": "✓"}, false, "│ ✓ INS │"},
		{map[string]string{"header.installed": "✓"}, true, "│ ✓   │"},
		{map[string]string{"header.installed": ""}, false, "│ INS │"},
		{nil, true, "│ INS │"},
	} {
		var b strings.Builder
		s := Style{Box: true, Unicode: true, Labels: map[string]string{"installed": "ins"}, Icons: c.icons}
		if c.alone {
			s.Alone = map[string]bool{"installed": true}
		}
		Human(&b, table, s)
		if !strings.Contains(b.String(), c.want) {
			t.Errorf("%v, alone %v: no %q in:\n%s", c.icons, c.alone, c.want, b.String())
		}
	}
}

// An out-of-date version, and the outdated column, take outdated.update's
// icon when a newer version can be installed, flagged or not; else
// outdated.flagged's.
func TestOutdatedIcons(t *testing.T) {
	table := Table{Fields: []string{"name", "version", "outdated", "_outdated"}, Rows: [][]string{
		{"a", "1.0", "update", "update"}, {"b", "2.0", "flagged", "flagged"},
		{"c", "3.0", "flagged,update", "flagged,update"},
	}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true, Icons: map[string]string{"outdated.update": "U", "outdated.flagged": "D"}})
	out := b.String()
	for _, want := range []string{"U 1.0", "U update", "D 2.0", "D flagged", "U 3.0", "U flagged,update"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// An icon with a style of its own, icon.KEY, takes it; its text keeps the
// field's, and an icon without one, the cell's: installed no's, dim.
func TestIconColors(t *testing.T) {
	table := Table{Fields: []string{"name", "installed"}, Rows: [][]string{{"a", "yes"}, {"b", "no"}}}
	var b strings.Builder
	Human(&b, table, Style{Colors: map[string]string{"installed": "32", "icon.installed.yes": "34"},
		Icons: map[string]string{"installed.yes": "✓", "installed.no": "·"}})
	out := b.String()
	for _, want := range []string{"\x1b[34m✓" + resetFore + " \x1b[32myes", "\x1b[2m· no"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%q", want, out)
		}
	}
}

// A column in Alone shows its icon without the word, in the icon's color,
// a field's icon too: the system's logo for every official repository.
func TestIconsAlone(t *testing.T) {
	table := Table{Fields: []string{"name", "installed", "repository"}, Rows: [][]string{
		{"a", "yes", "aur"}, {"b", "no", "extra"},
	}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true, Alone: map[string]bool{"installed": true, "repository": true},
		Icons: map[string]string{"installed.yes": "✓", "installed.no": "·", "repository.aur": "A", "repository": "L"}})
	out := b.String()
	for _, want := range []string{"│ ✓         │ A          │", "│ ·         │ L          │"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	b.Reset()
	Human(&b, table, Style{Colors: map[string]string{"icon.installed.yes": "34"}, Alone: map[string]bool{"installed": true},
		Icons: map[string]string{"installed.yes": "✓"}})
	if !strings.Contains(b.String(), "\x1b[34m✓"+resetFore) {
		t.Errorf("no colored icon in:\n%q", b.String())
	}
}

// An Alone column's header keeps its label where that does not widen the
// column, as where a value has no icon.
func TestAloneHeaderLabel(t *testing.T) {
	table := Table{Fields: []string{"name", "installed", "repository"}, Rows: [][]string{{"a", "yes", "testing"}}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true, Labels: map[string]string{"installed": "ins", "repository": "repo"},
		Alone: map[string]bool{"installed": true, "repository": true},
		Icons: map[string]string{"installed.yes": "✓", "header.installed": "I", "header.repository": "R"}})
	if out := b.String(); !strings.Contains(out, "│ I │ R REPO  │") {
		t.Errorf("headers:\n%s", out)
	}
}

// A Nerd Font glyph has a space after it, which Nerd Fonts draw over, but
// in narrow fonts; an emoji, two columns already, does not.
func TestRoomy(t *testing.T) {
	var s Style
	for icon, want := range map[string]string{"\uf0c0": "\uf0c0 ", "\U000f1322": "\U000f1322 ", "👥": "👥"} {
		if got := s.roomy(icon); got != want {
			t.Errorf("%q: %q, want %q", icon, got, want)
		}
	}
	if got := (Style{NarrowNerd: true}).roomy("\uf0c0"); got != "\uf0c0" {
		t.Errorf("nerd, narrow: %q", got)
	}
}

// A text's width counts its icons as measured: ⛩️ one column where the
// terminal moves one, and ⛩ within it not again.
func TestMeasuredWidth(t *testing.T) {
	SetMeasured(map[string]int{"⛩️": 1, "📦": 2})
	t.Cleanup(func() { SetMeasured(nil) })
	if got := Width("⛩️ extra"); got != 7 {
		t.Errorf("⛩️ extra: %d", got)
	}
	if got := Width("📦 ⛩️⛩️"); got != 5 {
		t.Errorf("📦 ⛩️⛩️: %d", got)
	}
	if len(measured) != 1 {
		t.Errorf("measured as Unicode says, kept: %v", measured)
	}
}

// Details keeps the words beside the icons of columns that stand alone in
// tables.
func TestDetailsKeepWords(t *testing.T) {
	table := Table{Fields: []string{"name", "origin"}, Rows: [][]string{{"fzf", "official"}}}
	var b strings.Builder
	Details(&b, table, Style{Box: true, Unicode: true, Alone: map[string]bool{"origin": true},
		Icons: map[string]string{"origin.official": "O"}})
	if !strings.Contains(b.String(), "O official") {
		t.Errorf("no word in:\n%s", b.String())
	}
}

// Details names fields by their titles, after their header icons only
// with TitleIcons.
func TestDetailsTitles(t *testing.T) {
	table := Table{Fields: []string{"name", "aur_votes", "debian_installs", "url"}, Rows: [][]string{{"fzf", "12", "3.75%", "u"}}}
	var b strings.Builder
	Details(&b, table, Style{Box: true, Unicode: true, TitleIcons: true, Icons: map[string]string{"header.aur_votes": "V"}})
	for _, want := range []string{"│ V AUR Votes ", "│ Debian Installs ", "│ URL "} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in:\n%s", want, b.String())
		}
	}
	b.Reset()
	Details(&b, table, Style{Box: true, Unicode: true, Icons: map[string]string{"header.aur_votes": "V"}})
	if !strings.Contains(b.String(), "│ AUR Votes ") {
		t.Errorf("an icon without TitleIcons:\n%s", b.String())
	}
}

// Sizes are right-aligned, bytes' unit padded as wide as KiB's, so that
// their numbers end in one column.
func TestSizeAlignment(t *testing.T) {
	table := Table{Fields: []string{"name", "size"}, Rows: [][]string{{"a", "512"}, {"b", "4739"}, {"c", "1288490189"}}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true})
	for _, want := range []string{"│  512   B │", "│ 4.63 KiB │", "│ 1.20 GiB │", "│     SIZE │"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in:\n%s", want, b.String())
		}
	}
}

// An installed, checked version with nothing to update has outdated.none's
// icon; one not installed, or not checked, none.
func TestUpToDateIcon(t *testing.T) {
	icons := map[string]string{"outdated.none": "=", "outdated.update": "U"}
	table := Table{Fields: []string{"name", "version", "installed", "_outdated"}, Rows: [][]string{
		{"a", "1.0", "yes", ""}, {"b", "2.0", "no", ""}, {"c", "3.0", "yes", "update"},
	}}
	var b strings.Builder
	Human(&b, table, Style{Box: true, Unicode: true, Icons: icons})
	for _, want := range []string{"│ = 1.0   │", "│ 2.0     │", "│ U 3.0   │"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in:\n%s", want, b.String())
		}
	}
	b.Reset()
	Human(&b, Table{Fields: []string{"name", "version"}, Rows: [][]string{{"a", "1.0"}}}, Style{Icons: icons})
	if strings.Contains(b.String(), "=") {
		t.Errorf("an unchecked version marked:\n%s", b.String())
	}
}

// Without colors, an out-of-date version is not red.
func TestMonoVersion(t *testing.T) {
	table := Table{Fields: []string{"name", "version", "_outdated"}, Rows: [][]string{{"a", "1.0", "update"}}}
	var b strings.Builder
	Human(&b, table, Style{Colors: map[string]string{"name": "1"}, Mono: true})
	if strings.Contains(b.String(), "\x1b[31m") {
		t.Errorf("red in:\n%q", b.String())
	}
}
