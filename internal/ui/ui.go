// Package ui sets up what upkg prints and how: the output format, the
// terminal, the human style, and the messages on stderr.
package ui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
)

// Formats.
const (
	Human = "human"
	Text  = "text"
	JSON  = "json"
	Auto  = "auto" // human on a terminal, else text
)

// defaultColors are each field's SGR code in human output, and zebra the
// shaded rows'; [style.fields] adds to them or changes them, and header
// sets the headers'.
const defaultColors = "zebra=48;5;236:name=1;35:package=1;35:version=36:" +
	"repository=34:size=36:path=36:" +
	"license=33:url=4;34:source=4:" +
	"depends=2:aur_votes=33:aur_popularity=32:" +
	"arch_installs=32:debian_installs=32:" +
	"rank=1;32:" +
	// apply's actions: green adds, cyan only records, yellow is drift,
	// red removes or fails, dim leaves alone.
	"action.install=1;32:action.install-dep=32:action.mark=1;36:action.mark-dep=36:" +
	"action.drift=1;33:" +
	"action.remove=1;31:action.keep=2:action.absent=2:action.ambiguous=1;35:" +
	"action.unknown=1;31:" +
	"installed=32:Totals=1;35:grows=31:shrinks=32:" +
	// config's: what you set stands out, the defaults do not.
	"setting=1:from.environment=1;33:from.default=2"

// Defaults are the values of the settings Setup reads, when not set.
var Defaults = map[string]string{
	"output": Auto, "search_order": "last", "table": "box", "footer": "4", "links": "auto",
}

// defaultLabels are the human headers' labels; [style.labels] adds to them.
const defaultLabels = "repository=REPO:installed=INS"

// UI is how upkg prints.
type UI struct {
	Format      string
	Style       output.Style
	Out, Err    io.Writer
	SearchOrder string // first or last: where search's most relevant go

	info, failure, reset string // the messages' SGR sequences
	dim, command         string // the dry runs'
}

// Terminal tells whether a stream is a terminal, and its width.
type Terminal struct {
	IsTerminal func(*os.File) bool
	Width      func() int
}

// RealTerminal asks the system.
var RealTerminal = Terminal{IsTerminal: isTerminal, Width: ttyWidth}

// Problem is a setting upkg cannot use; Code is the exit code.
type Problem struct {
	Message string
	Code    int
}

func (p *Problem) Error() string { return p.Message }

// Setup reads the format from -o, else UPKG_OUTPUT, else auto: human on a
// terminal and text otherwise; then the human style from the settings and
// the terminal.
func Setup(formatOption string, s config.Settings, environ []string, term Terminal) (*UI, error) {
	env := environMap(environ)
	stdoutTerminal := term.IsTerminal(os.Stdout)
	u := &UI{Out: os.Stdout, Err: os.Stderr}
	u.Format = formatOption
	if u.Format == "" {
		u.Format = s.Get("output")
	}
	if u.Format == "" || u.Format == Auto {
		u.Format = Text
		if stdoutTerminal {
			u.Format = Human
		}
	}
	switch u.Format {
	case Human, Text, JSON:
	default:
		return nil, &Problem{fmt.Sprintf("Unknown output format: %s (auto, human, text, or json)", u.Format), 1}
	}
	u.SearchOrder = s.Or("search_order", Defaults["search_order"])
	if u.SearchOrder != "first" && u.SearchOrder != "last" {
		return nil, &Problem{fmt.Sprintf("Unknown search order: %s (first or last)", s.Get("search_order")), 1}
	}
	table := s.Or("table", Defaults["table"])
	if table != "box" && table != "plain" {
		return nil, &Problem{fmt.Sprintf("Unknown table style: %s (box or plain)", table), 1}
	}

	// The header is repeated at the bottom of a table over this many rows.
	footer, err := strconv.Atoi(s.Or("footer", Defaults["footer"]))
	if err != nil || footer < 0 {
		return nil, &Problem{fmt.Sprintf("Bad footer: %s (a number of rows)", s.Get("footer")), 1}
	}

	// The terminal's width: COLUMNS when exported, else asked.
	width := atoi(env["COLUMNS"])
	if stdoutTerminal && width == 0 {
		width = term.Width()
	}
	u.Style = output.Style{
		Box:     table == "box",
		Unicode: utf8Locale(env),
		Width:   width,
		Labels:  overlay(pairs(defaultLabels), s.Table("style.labels")),
		Footer:  footer,
	}
	human := stdoutTerminal && u.Format == Human
	// Links in terminals that show them; the Linux console would print them.
	if human {
		switch s.Or("links", Defaults["links"]) + "/" + env["TERM"] {
		case "auto/linux", "auto/dumb", "auto/":
		default:
			u.Style.Links = s.Get("links") != "off"
		}
	}
	if env["NO_COLOR"] != "" {
		return u, nil
	}
	if human {
		colors := overlay(pairs(defaultColors), s.Table("style.fields"))
		// header and zebra are the headers' and the shaded rows' codes, not
		// fields'; an empty zebra shades none.
		head, set := colors["header"]
		if !set {
			head = "1;4;34"
			if u.Style.Box {
				head = "1;34"
			}
		}
		u.Style.Head, u.Style.Zebra = head, colors["zebra"]
		delete(colors, "header")
		delete(colors, "zebra")
		u.Style.Key = "1;34"
		u.Style.Colors = colors
		u.dim, u.command, u.reset = "\x1b[2m", "\x1b[33m", "\x1b[0m"
	}
	if term.IsTerminal(os.Stderr) {
		u.info, u.failure = "\x1b[1;36m", "\x1b[1;31m"
		if u.reset == "" {
			u.reset = "\x1b[0m"
		}
	}
	return u, nil
}

// Info prints a message on stderr.
func (u *UI) Info(format string, args ...any) {
	fmt.Fprintf(u.Err, "%supkg:%s %s\n", u.info, u.messageReset(), fmt.Sprintf(format, args...))
}

// Confirm asks a yes-or-no question on stderr, yes by default, and reads
// the answer from in: an empty line or one starting with y is yes; the end
// of the input is no.
func (u *UI) Confirm(in io.Reader, question string) bool {
	fmt.Fprintf(u.Err, "%supkg:%s %s [Y/n] ", u.info, u.messageReset(), question)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		fmt.Fprintln(u.Err)
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "" || strings.HasPrefix(answer, "y")
}

// Error prints an error on stderr.
func (u *UI) Error(format string, args ...any) {
	fmt.Fprintf(u.Err, "%supkg: error:%s %s\n", u.failure, u.messageReset(), fmt.Sprintf(format, args...))
}

func (u *UI) messageReset() string {
	if u.info == "" {
		return ""
	}
	return "\x1b[0m"
}

// DryRunStyle returns the dry run's label, command, and reset sequences.
func (u *UI) DryRunStyle() (dim, command, reset string) {
	if u.dim == "" {
		return "", "", ""
	}
	return u.dim, u.command, u.reset
}

// DefaultLabels returns the built-in labels, in order.
func DefaultLabels() [][2]string { return orderedPairs(defaultLabels) }

// DefaultColors returns the built-in colors, in order, with the headers'
// in a box.
func DefaultColors() [][2]string {
	return append(orderedPairs(defaultColors), [2]string{"header", "1;34"})
}

// orderedPairs reads field=value pairs separated by colons, in order.
func orderedPairs(spec string) [][2]string {
	var list [][2]string
	for _, pair := range strings.Split(spec, ":") {
		if key, value, found := strings.Cut(pair, "="); found && key != "" {
			list = append(list, [2]string{key, value})
		}
	}
	return list
}

// overlay sets entries over defaults, and returns them.
func overlay(defaults, entries map[string]string) map[string]string {
	for key, value := range entries {
		defaults[key] = value
	}
	return defaults
}

// pairs reads field=value pairs separated by colons; later ones win.
func pairs(spec string) map[string]string {
	m := map[string]string{}
	for _, pair := range strings.Split(spec, ":") {
		if key, value, found := strings.Cut(pair, "="); found && key != "" {
			m[key] = value
		}
	}
	return m
}

func utf8Locale(env map[string]string) bool {
	locale := env["LC_ALL"]
	if locale == "" {
		locale = env["LC_CTYPE"]
	}
	if locale == "" {
		locale = env["LANG"]
	}
	locale = strings.ToLower(locale)
	return strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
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

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// ttyWidth asks stty for the terminal's width, as the shell version does:
// portable to every system upkg runs on.
func ttyWidth() int {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 0
	}
	defer tty.Close()
	cmd := exec.Command("stty", "size")
	cmd.Stdin = tty
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return 0
	}
	return atoi(fields[1])
}
