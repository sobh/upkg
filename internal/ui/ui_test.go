package ui

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/sobh/upkg/internal/color"
	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
)

func terminal(stdout, stderr bool, width int) Terminal {
	return Terminal{
		IsTerminal: func(f *os.File) bool {
			if f == os.Stdout {
				return stdout
			}
			return stderr
		},
		Width: func() int { return width },
	}
}

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		option, setting string
		tty             bool
		want            string
	}{
		{"", "", true, Human}, {"", "", false, Text},
		{"", "json", true, JSON}, {"text", "json", true, Text},
	} {
		s := config.Settings{}
		if c.setting != "" {
			s["output"] = c.setting
		}
		u, err := Setup(c.option, s, nil, terminal(c.tty, false, 80))
		if err != nil || u.Format != c.want {
			t.Errorf("%+v: %v, %v", c, u, err)
		}
	}
}

func TestProblems(t *testing.T) {
	for _, s := range []config.Settings{
		{"output": "yaml"}, {"table": "round"}, {"search_order": "middle"},
	} {
		_, err := Setup("", s, nil, terminal(true, false, 80))
		var problem *Problem
		if !errors.As(err, &problem) || problem.Code != 1 {
			t.Errorf("%v: err = %v", s, err)
		}
	}
}

func TestStyle(t *testing.T) {
	s := config.Settings{"style.fields.name": color.Spec{Foreground: "cyan", Bold: true}.Encode(), "style.fields.zebra": color.Spec{}.Encode(), "style.labels.installed": "INSTALLED"}
	u, err := Setup("", s, []string{"LANG=en_US.UTF-8", "TERM=alacritty", "COLUMNS=90"}, terminal(true, true, 120))
	if err != nil {
		t.Fatal(err)
	}
	st := u.Style
	if !st.Box || !st.Unicode || st.Width != 90 || !st.Links {
		t.Errorf("style = %+v", st)
	}
	if st.Colors["name"] != "1;36" || st.Colors["version"] != "36" {
		t.Errorf("colors: name %q, version %q", st.Colors["name"], st.Colors["version"])
	}
	if st.Labels["installed"] != "INSTALLED" || st.Labels["repository"] != "REPO" {
		t.Errorf("labels = %v", st.Labels)
	}
	if st.Zebra != "" || st.Head != "1;34" {
		t.Errorf("zebra %q, head %q", st.Zebra, st.Head)
	}
	if _, set := st.Colors["zebra"]; set {
		t.Error("zebra is a field's color")
	}
	u, _ = Setup("", config.Settings{"style.fields.header": color.Spec{Foreground: "magenta", Bold: true}.Encode(), "table": "plain"}, []string{"TERM=xterm-256color"}, terminal(true, true, 80))
	if u.Style.Head != "1;35" || u.Style.Zebra != "100" {
		t.Errorf("header %q, zebra %q", u.Style.Head, u.Style.Zebra)
	}
}

// Styles are words, written for the depth: style.color, else the
// terminal's, never more than the terminal can show; a style upkg cannot
// read is a warning, and the field keeps its default.
func TestDepth(t *testing.T) {
	fields := config.Settings{"style.fields.name": color.Spec{Foreground: "#ff0000", Bold: true}.Encode(),
		"style.fields.version": color.Spec{Foreground: "purple"}.Encode()}
	for _, c := range []struct {
		setting, term string
		name, zebra   string
	}{
		{"", "foot", "1;38;2;255;0;0", "100"},
		{"256", "foot", "1;38;5;196", "100"},
		{"truecolor", "linux", "1;91", "100"}, // the console caps it
		{"16", "xterm-256color", "1;91", "100"},
	} {
		s := config.Settings{"style.color": c.setting}
		for k, v := range fields {
			s[k] = v
		}
		u, err := Setup("", s, []string{"TERM=" + c.term}, terminal(true, true, 80))
		if err != nil {
			t.Fatal(err)
		}
		if u.Style.Colors["name"] != c.name || u.Style.Zebra != c.zebra {
			t.Errorf("%s on %s: name %q, zebra %q; want %q, %q", c.setting, c.term, u.Style.Colors["name"], u.Style.Zebra, c.name, c.zebra)
		}
		if u.Style.Colors["version"] != "36" || len(u.Warnings) != 1 {
			t.Errorf("a bad style: version %q, warnings %v", u.Style.Colors["version"], u.Warnings)
		}
	}
	if u, _ := Setup("", config.Settings{"style.color": "off"}, []string{"TERM=foot"}, terminal(true, true, 80)); u.Style.Colors != nil {
		t.Error("colors with style.color off")
	}
	if _, err := Setup("", config.Settings{"style.color": "lots"}, []string{"TERM=foot"}, terminal(true, true, 80)); err == nil {
		t.Error("style.color lots")
	}
}

// auto is human on a terminal, else text, as when unset.
func TestAuto(t *testing.T) {
	for onTerminal, want := range map[bool]string{true: Human, false: Text} {
		u, err := Setup("", config.Settings{"output": Auto}, nil, terminal(onTerminal, false, 80))
		if err != nil || u.Format != want {
			t.Errorf("terminal %v: %v, %v; want %s", onTerminal, u, err, want)
		}
	}
	if u, _ := Setup(Auto, config.Settings{"output": JSON}, nil, terminal(false, false, 80)); u.Format != Text {
		t.Errorf("-o auto over output = json: %s", u.Format)
	}
}

// NO_COLOR keeps attributes, which no-color.org leaves alone, and drops
// colors: bold names, dim dependencies, no shading, no red versions; the
// console has no links. Piped, there is no style at all.
func TestNoColorAndConsole(t *testing.T) {
	u, _ := Setup("", config.Settings{}, []string{"TERM=linux", "NO_COLOR=1"}, terminal(true, true, 80))
	st := u.Style
	if !st.Mono || st.Colors["name"] != "1" || st.Colors["depends"] != "2" || st.Colors["version"] != "" ||
		st.Zebra != "" || st.Head != "1" || st.Links {
		t.Errorf("style = %+v", st)
	}
	if dim, command, _ := u.DryRunStyle(); dim != "\x1b[2m" || command != "" {
		t.Errorf("dry run: %q, %q", dim, command)
	}
	if u.info != "\x1b[1m" {
		t.Errorf("messages: %q", u.info)
	}
	u, _ = Setup("", config.Settings{}, []string{"TERM=xterm"}, terminal(false, false, 0))
	if u.Style.Colors != nil || u.Style.Links || u.Style.Width != 0 {
		t.Errorf("piped style = %+v", u.Style)
	}
}

// Icons: style.icons.show auto shows them where the terminal can, not
// without UTF-8 nor on the console, whatever the set; off, nowhere. The set
// is style.icons.set, emoji by default; auto, nerd where the terminal has
// Nerd Font symbols, else unicode.
func TestIconSet(t *testing.T) {
	for _, c := range []struct {
		show, set string
		env       []string
		want      string
	}{
		{"", "", []string{"TERM=foot", "LANG=en_US.UTF-8"}, "emoji"},
		{"", "auto", []string{"TERM=foot", "LANG=en_US.UTF-8"}, "unicode"},
		{"", "auto", []string{"TERM=xterm-ghostty", "LANG=en_US.UTF-8"}, "nerd"},
		{"", "auto", []string{"TERM=xterm-256color", "TERM_PROGRAM=WezTerm", "LANG=en_US.UTF-8"}, "nerd"},
		{"", "emoji", []string{"TERM=foot", "LANG=en_US.UTF-8"}, "emoji"},
		{"auto", "emoji", []string{"TERM=foot", "LANG=C"}, "off"},
		{"", "nerd", []string{"TERM=linux", "LANG=en_US.UTF-8"}, "off"},
		{"off", "", []string{"TERM=xterm-ghostty", "LANG=en_US.UTF-8"}, "off"},
		{"off", "emoji", []string{"TERM=foot", "LANG=en_US.UTF-8"}, "off"},
	} {
		s := config.Settings{"style.icons.show": c.show, "style.icons.set": c.set, "style.icons.totals": "T"}
		u, err := Setup("", s, c.env, terminal(true, true, 80))
		if err != nil {
			t.Fatal(err)
		}
		if u.IconSet != c.want {
			t.Errorf("%q, %q with %v: %s, want %s", c.show, c.set, c.env, u.IconSet, c.want)
		}
		if (u.Style.Icons != nil) != (c.want != "off") || c.want != "off" && u.Style.Icons["totals"] != "T" {
			t.Errorf("%q, %q with %v: icons %v", c.show, c.set, c.env, u.Style.Icons)
		}
	}
	for _, s := range []config.Settings{{"style.icons.set": "fancy"}, {"style.icons.set": "off"}, {"style.icons.show": "always"}} {
		if _, err := Setup("", s, nil, terminal(true, true, 80)); err == nil {
			t.Errorf("%v: no problem", s)
		}
	}
}

// Heatmaps: style.heatmap's columns, sizes from heat-low to heat-high and
// the rest the other way; none for off, nor where style.fields sets the
// field's color; three steps on 16 colors.
func TestHeatmap(t *testing.T) {
	env := []string{"TERM=foot", "COLORFGBG=15;0"}
	u, _ := Setup("", config.Settings{}, env, terminal(true, true, 80))
	size, rank := u.Style.Heat["size"], u.Style.Heat["rank"]
	if len(u.Style.Heat) != len(Heatable) || len(size) != 16 || size[0] != "32" || size[15] != "31" || rank[0] != "31" {
		t.Errorf("heat = %v", u.Style.Heat)
	}
	u, _ = Setup("", config.Settings{"style.heatmap": "size,stars", "style.fields.size": color.Spec{Foreground: "red"}.Encode()}, env, terminal(true, true, 80))
	if len(u.Style.Heat) != 0 || len(u.Warnings) != 1 {
		t.Errorf("heat = %v, warnings %v", u.Style.Heat, u.Warnings)
	}
	u, _ = Setup("", config.Settings{"style.heatmap": "off"}, env, terminal(true, true, 80))
	if u.Style.Heat != nil {
		t.Errorf("heat with off: %v", u.Style.Heat)
	}
	u, _ = Setup("", config.Settings{"style.color": "16"}, env, terminal(true, true, 80))
	if got := strings.Join(u.Style.Heat["size"], ","); got != "32,,31" {
		t.Errorf("16 colors: %q", got)
	}
}

// Icons stand alone in action, installed, explicit, outdated, origin, rank, and
// worth by default; off
// for none, and none without icons.
func TestIconsAlone(t *testing.T) {
	env := []string{"TERM=foot", "LANG=en_US.UTF-8"}
	u, _ := Setup("", config.Settings{}, env, terminal(true, true, 80))
	if !u.Style.Alone["action"] || !u.Style.Alone["installed"] || !u.Style.Alone["explicit"] ||
		!u.Style.Alone["outdated"] || !u.Style.Alone["origin"] || !u.Style.Alone["rank"] ||
		!u.Style.Alone["worth"] || len(u.Style.Alone) != 7 {
		t.Errorf("alone = %v", u.Style.Alone)
	}
	u, _ = Setup("", config.Settings{"style.icons.alone": "off"}, env, terminal(true, true, 80))
	if u.Style.Alone != nil {
		t.Errorf("alone with off: %v", u.Style.Alone)
	}
	u, _ = Setup("", config.Settings{"style.icons.show": "off"}, env, terminal(true, true, 80))
	if u.Style.Alone != nil {
		t.Errorf("alone without icons: %v", u.Style.Alone)
	}
}

// style.icons.nerd: wide by default, narrow for Mono fonts; anything else
// is a problem.
func TestNerdWidth(t *testing.T) {
	env := []string{"TERM=foot", "LANG=en_US.UTF-8"}
	if u, _ := Setup("", config.Settings{}, env, terminal(true, true, 80)); u.Style.NarrowNerd {
		t.Error("narrow by default")
	}
	if u, _ := Setup("", config.Settings{"style.icons.nerd": "narrow"}, env, terminal(true, true, 80)); !u.Style.NarrowNerd {
		t.Error("wide with narrow")
	}
	if _, err := Setup("", config.Settings{"style.icons.nerd": "thin"}, env, terminal(true, true, 80)); err == nil {
		t.Error("style.icons.nerd thin")
	}
}

// The icons' widths are measured on a terminal, once each, and Width
// counts them so; not when piped, nor without icons.
func TestMeasureIcons(t *testing.T) {
	var asked []string
	tty := terminal(true, true, 80)
	tty.Measure = func(texts []string) map[string]int {
		asked = texts
		return map[string]int{"📦": 1}
	}
	env := []string{"TERM=foot", "LANG=en_US.UTF-8"}
	u, _ := Setup("", config.Settings{"style.icons.totals": "📦", "style.icons.header.name": "📦"}, env, tty)
	t.Cleanup(func() { output.SetMeasured(nil) })
	if u.IconWidths["📦"] != 1 || output.Width("📦") != 1 {
		t.Errorf("widths %v, Width %d", u.IconWidths, output.Width("📦"))
	}
	if strings.Count(strings.Join(asked, " "), "📦") != 1 {
		t.Errorf("asked: %v", asked)
	}
	asked = nil
	tty.IsTerminal = func(*os.File) bool { return false }
	if u, _ := Setup("", config.Settings{}, env, tty); u.IconWidths != nil || asked != nil {
		t.Errorf("piped: %v, asked %v", u.IconWidths, asked)
	}
}

// style.icons.info puts header icons beside info's field names; off by
// default.
func TestTitleIcons(t *testing.T) {
	env := []string{"TERM=foot", "LANG=en_US.UTF-8"}
	if u, _ := Setup("", config.Settings{}, env, terminal(true, true, 80)); u.Style.TitleIcons {
		t.Error("on by default")
	}
	if u, _ := Setup("", config.Settings{"style.icons.info": "true"}, env, terminal(true, true, 80)); !u.Style.TitleIcons {
		t.Error("off with true")
	}
}

// key, info's field names' style, is set in style.fields as header is, and
// is not a field's color.
func TestKeyStyle(t *testing.T) {
	env := []string{"TERM=xterm-256color", "COLORFGBG=15;0"}
	u, _ := Setup("", config.Settings{"style.fields.key": color.Spec{Foreground: "magenta", Bold: true}.Encode()}, env, terminal(true, true, 80))
	if u.Style.Key != "1;35" {
		t.Errorf("key %q", u.Style.Key)
	}
	if _, set := u.Style.Colors["key"]; set {
		t.Error("key is a field's color")
	}
	if u, _ := Setup("", config.Settings{}, env, terminal(true, true, 80)); u.Style.Key != "1;34" {
		t.Errorf("default key %q", u.Style.Key)
	}
}

// [style.roles] restyles a role over the theme's, and every field of it; a
// role may name the theme's other roles, as its background their color; a
// bad one is a warning, and the theme's stays.
func TestRoles(t *testing.T) {
	env := []string{"TERM=xterm-256color", "COLORFGBG=15;0"}
	s := config.Settings{
		"style.roles.warn":   color.Spec{Foreground: "#ff8800", Bold: true}.Encode(),
		"style.roles.zebra":  color.Spec{Background: "bad", Underline: true}.Encode(),
		"style.roles.accent": color.Spec{Foreground: "purple"}.Encode(),
	}
	u, _ := Setup("", s, env, terminal(true, true, 80))
	if u.Style.Colors["action.drift"] != "1;38;5;208" || u.Style.Colors["outdated"] != "1;38;5;208" {
		t.Errorf("warn's fields: drift %q, outdated %q", u.Style.Colors["action.drift"], u.Style.Colors["outdated"])
	}
	if u.Style.Zebra != "4;41" {
		t.Errorf("zebra %q", u.Style.Zebra)
	}
	if u.Style.Colors["name"] != "1;35" || len(u.Warnings) != 1 || !strings.Contains(u.Warnings[0], "style.roles.accent") {
		t.Errorf("a bad role: name %q, warnings %v", u.Style.Colors["name"], u.Warnings)
	}
}
