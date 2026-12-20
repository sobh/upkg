package main

import (
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	for _, c := range []struct {
		args []string
		want options
		rest string
		code int
		done bool
	}{
		{[]string{"-n", "search", "x"}, options{dryRun: true}, "search x", 0, false},
		{[]string{"-ojson", "-c", "name,rank", "search"}, options{output: "json", columns: "name,rank"}, "search", 0, false},
		{[]string{"-no", "text", "info"}, options{dryRun: true, output: "text"}, "info", 0, false},
		{[]string{"--", "-n"}, options{}, "-n", 0, false},
		{[]string{"-o"}, options{}, "", exitUsage, true},
		{[]string{"-x"}, options{}, "", exitUsage, true},
	} {
		opts, rest, code, done := parseOptions(c.args)
		joined := ""
		for i, word := range rest {
			if i > 0 {
				joined += " "
			}
			joined += word
		}
		if done != c.done || code != c.code || (!done && (opts != c.want || joined != c.rest)) {
			t.Errorf("parseOptions(%q) = %+v, %q, %d, %v", c.args, opts, joined, code, done)
		}
	}
}

func TestExpandCommand(t *testing.T) {
	for word, want := range map[string]string{
		"install": "install", "ins": "install", "inf": "info", "c": "catalog",
		"v": "versions", "version": "versions", "up": "upgrade", "help": "help",
	} {
		if got, err := expandCommand(word, commands); err != nil || got != want {
			t.Errorf("expandCommand(%q) = %q, %v; want %q", word, got, err, want)
		}
	}
	for word, want := range map[string]string{
		"in": "Ambiguous command 'in': install info",
		"x":  "Unknown command: x",
		"":   "Unknown command: none",
	} {
		if _, err := expandCommand(word, commands); err == nil || err.Error() != want {
			t.Errorf("expandCommand(%q) error = %v; want %q", word, err, want)
		}
	}
}

// The help names every command but help itself, which -h is.
func TestHelpNamesCommands(t *testing.T) {
	for _, command := range commands {
		if command == "help" {
			continue
		}
		if !strings.Contains(help, "\n  "+command+" ") && !strings.Contains(help, "\n  "+command+"\n") {
			t.Errorf("help.txt does not name the command %s", command)
		}
	}
}
