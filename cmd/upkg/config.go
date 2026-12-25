package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/repology"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/ui"
	"github.com/spf13/cobra"
)

// configCommand is upkg config.
func (a *app) configCommand() *cobra.Command {
	return a.command("config [SETTING...]", "Print the settings, their values, and where they come from", details{
		long: `Print every setting, the value upkg uses, and where it comes from: the
environment, ~/.config/upkg/config (under XDG_CONFIG_HOME when set),
/etc/upkg/config, or upkg's default, in that order of precedence. With
settings named, print their values alone, a line each; a setting may be named
without UPKG_ and in any case, such as table for UPKG_TABLE.`,
		example: `  upkg config
  upkg config table lists`}, cobra.FixedCompletions(config.Keys, cobra.ShellCompDirectiveNoFileComp), a.showConfig)
}

// configFields are config's columns: from is where the value comes from.
var configFields = []string{"setting", "value", "from"}

// showConfig prints every setting, its value, and where the value comes
// from: the environment, a config file, or upkg's default; with keys,
// their values alone, a line each.
func (a *app) showConfig(args []string) int {
	keys := config.Keys
	if len(args) > 0 {
		keys = nil
		for _, arg := range args {
			key := settingKey(arg)
			if key == "" {
				return a.usage("Unknown setting: %s; the settings: %s", arg, strings.Join(config.Keys, ", "))
			}
			keys = append(keys, key)
		}
		for _, key := range keys {
			value, _ := a.setting(key)
			a.ui.Out.Write([]byte(value + "\n"))
		}
		return a.badSetting
	}
	var rows [][]string
	for _, key := range keys {
		value, source := a.setting(key)
		rows = append(rows, []string{key, value, source})
	}
	if code := a.done(a.render(output.Table{Fields: configFields, Rows: rows}, false, a.columnsFor("", ""))); code != exitOK {
		return code
	}
	return a.badSetting
}

// settingKey returns the setting a word names: its name, in any case, or
// without UPKG_, such as table for UPKG_TABLE; "" for none.
func settingKey(word string) string {
	word = strings.ToUpper(word)
	for _, key := range config.Keys {
		if word == key || "UPKG_"+word == key {
			return key
		}
	}
	return ""
}

// setting returns a setting's value and its source: the environment, the
// config file, shortened under the home directory, or the default. An
// empty value is the default, though it hides the files' values.
func (a *app) setting(key string) (value, source string) {
	value, set := a.settings.Lookup(key)
	if !set {
		return a.settingDefault(key), "default"
	}
	source = a.sources[key]
	if home := a.env["HOME"]; home != "" && strings.HasPrefix(source, home+"/") {
		source = "~" + source[len(home):]
	}
	if fallback := a.settingDefault(key); value == "" && fallback != "" {
		return fallback, source + ", empty"
	}
	return value, source
}

// settingDefault returns what upkg uses for a setting that is not set,
// here; "" for none, as for UPKG_COLORS, whose defaults are built in.
func (a *app) settingDefault(key string) string {
	switch key {
	case "UPKG_LISTS":
		return filepath.Join(a.configDir(), "upkg")
	case "UPKG_HOST":
		return systemHostName()
	case "UPKG_SYSTEM":
		return system.Detect("", exec.LookPath)
	case "UPKG_AUR_HELPER":
		if a.system == "arch" {
			if b, ok := a.backend().(interface{ Helper() string }); ok {
				return b.Helper()
			}
		}
	case "UPKG_LS_COLUMNS":
		return lsColumns
	case "UPKG_SEARCH_COLUMNS":
		return searchColumns
	case "UPKG_REPOLOGY":
		return "on"
	case "UPKG_REPOLOGY_REPO":
		if slices.Contains(system.Systems, a.system) {
			return repology.Repo(a.system, a.system, "",
				a.settings.Or("UPKG_DEBIAN_REPOLOGY", debianRepology),
				a.settings.Or("UPKG_FEDORA_REPOLOGY", fedoraRepology))
		}
	case "UPKG_DEBIAN_REPOLOGY":
		return debianRepology
	case "UPKG_FEDORA_REPOLOGY":
		return fedoraRepology
	case "UPKG_CACHE":
		return defaultCache
	}
	return ui.Defaults[key]
}
