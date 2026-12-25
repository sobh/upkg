// Package config reads upkg's settings: the environment, the user's config
// file, and the system's, in that order of precedence.
package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Keys are the settings a config file may hold.
var Keys = []string{
	"UPKG_INDEX", "UPKG_LISTS", "UPKG_HOST", "UPKG_LS_COLUMNS", "UPKG_AUR_HELPER", "UPKG_GROUPS", "UPKG_OUTPUT",
	"UPKG_COLORS", "UPKG_TABLE", "UPKG_HEADER", "UPKG_FOOTER", "UPKG_ZEBRA", "UPKG_LINKS",
	"UPKG_LABELS", "UPKG_SEARCH_COLUMNS", "UPKG_SHOW_COLUMNS",
	"UPKG_SEARCH_ORDER", "UPKG_REPOLOGY", "UPKG_REPOLOGY_REPO",
	"UPKG_DEBIAN_REPOLOGY", "UPKG_FEDORA_REPOLOGY", "UPKG_SYSTEM",
	"UPKG_CACHE", "UPKG_SYNC_URL", "NO_COLOR",
}

// SystemFile is the system-wide config file.
const SystemFile = "/etc/upkg/config"

// Settings holds the settings that are set, empty values included: an
// empty UPKG_ZEBRA means no shading, not the default.
type Settings map[string]string

// Get returns a setting's value, or "" when it is not set.
func (s Settings) Get(key string) string { return s[key] }

// Lookup returns a setting's value and whether it is set.
func (s Settings) Lookup(key string) (string, bool) {
	value, ok := s[key]
	return value, ok
}

// Or returns a setting's value, or fallback when it is not set or empty.
func (s Settings) Or(key, fallback string) string {
	if value := s[key]; value != "" {
		return value
	}
	return fallback
}

// Problem is a line of a config file that upkg cannot use.
type Problem struct {
	File string
	Line int
	Text string
}

func (p Problem) Error() string {
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Text)
}

// UserFile returns the user's config file: under XDG_CONFIG_HOME when it is
// set, else under ~/.config.
func UserFile(environ []string) string {
	env := toMap(environ)
	if base := env["XDG_CONFIG_HOME"]; base != "" {
		return filepath.Join(base, "upkg", "config")
	}
	return filepath.Join(env["HOME"], ".config", "upkg", "config")
}

// Load reads the settings: the environment's first, then the files', each
// only where nothing before set the key. A file that is missing or
// unreadable is skipped; its unusable lines come back as problems.
func Load(environ []string, files ...string) (Settings, []Problem) {
	settings := Settings{}
	env := toMap(environ)
	for _, key := range Keys {
		if value, ok := env[key]; ok {
			settings[key] = value
		}
	}
	var problems []Problem
	for _, name := range files {
		file, err := os.Open(name)
		if err != nil {
			continue
		}
		problems = append(problems, parse(name, file, settings)...)
		file.Close()
	}
	return settings, problems
}

// parse adds a file's settings that are not set yet. Lines are KEY=value,
// the value optionally in single or double quotes; lines starting with #
// are comments. The file is read, never run.
func parse(name string, r io.Reader, settings Settings) []Problem {
	var problems []Problem
	scanner := bufio.NewScanner(r)
	number := 0
	for scanner.Scan() {
		number++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			problems = append(problems, Problem{name, number, "not KEY=value: " + line})
			continue
		}
		if !slices.Contains(Keys, key) {
			problems = append(problems, Problem{name, number, "unknown setting: " + key})
			continue
		}
		if _, set := settings[key]; set {
			continue
		}
		settings[key] = unquote(value)
	}
	return problems
}

// unquote removes one pair of surrounding single or double quotes.
func unquote(value string) string {
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' || first == '\'') && first == last {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func toMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		if key, value, found := strings.Cut(entry, "="); found {
			env[key] = value
		}
	}
	return env
}
