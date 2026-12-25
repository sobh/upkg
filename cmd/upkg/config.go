package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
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
environment, ~/.config/upkg/config.toml (under XDG_CONFIG_HOME when set),
/etc/upkg/config.toml, or upkg's default, in that order of precedence. With
settings named, print their values alone, a line each: a setting is named by
its key, such as columns.ls, or its environment variable, with or without
UPKG_ and in any case, such as ls_columns.`,
		example: `  upkg config
  upkg config table columns.ls`}, a.completeSettings, a.showConfig)
}

// configFields are config's columns: env is the setting's environment
// variable, and from is where the value comes from.
var configFields = []string{"setting", "env", "value", "from"}

// showConfig prints every setting, and each entry of a table that is set:
// its value, and where the value comes from; with settings named, their
// values alone, a line each.
func (a *app) showConfig(args []string) int {
	if len(args) > 0 {
		var names []string
		for _, arg := range args {
			name := a.settingName(arg)
			if name == "" {
				return a.usage("Unknown setting: %s; the settings: %s", arg, strings.Join(settingNames(), ", "))
			}
			names = append(names, name)
		}
		for _, name := range names {
			value, _ := a.setting(name)
			a.ui.Out.Write([]byte(value + "\n"))
		}
		return a.badSetting
	}
	var rows [][]string
	for _, k := range config.Keys {
		if k.Kind != config.Table {
			value, source := a.setting(k.Name)
			rows = append(rows, []string{k.Name, k.Env, value, source})
			continue
		}
		entries := a.settings.Table(k.Name)
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value, source := a.setting(k.Name + "." + key)
			rows = append(rows, []string{k.Name + "." + key, "", value, source})
		}
	}
	if code := a.done(a.render(output.Table{Fields: configFields, Rows: rows}, false, a.columnsFor("", ""))); code != exitOK {
		return code
	}
	return a.badSetting
}

// settingNames returns the settings' names, tables' as TABLE.KEY.
func settingNames() []string {
	var names []string
	for _, k := range config.Keys {
		if k.Kind == config.Table {
			names = append(names, k.Name+".KEY")
		} else {
			names = append(names, k.Name)
		}
	}
	return names
}

// settingName returns the setting a word names: its key, a table's entry
// such as labels.repository, or its environment variable, in any case and
// with or without UPKG_; "" for none.
func (a *app) settingName(word string) string {
	if k, ok := config.Lookup(word); ok && (k.Kind != config.Table || word != k.Name) {
		return word
	}
	upper := strings.ToUpper(word)
	for _, k := range config.Keys {
		if k.Env != "" && (upper == k.Env || "UPKG_"+upper == k.Env) {
			return k.Name
		}
	}
	return ""
}

// completeSettings completes config's arguments: the settings' keys, and
// the entries of tables that are set.
func (a *app) completeSettings(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	var names []string
	for _, k := range config.Keys {
		if k.Kind != config.Table {
			names = append(names, k.Name+"\t"+k.Env)
			continue
		}
		for key := range a.settings.Table(k.Name) {
			names = append(names, k.Name+"."+key)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// setting returns a setting's value and its source: the environment, the
// config file, shortened under the home directory, or the default. An
// empty value is the default, though it hides the files' values.
func (a *app) setting(name string) (value, source string) {
	value, set := a.settings.Lookup(name)
	if !set {
		return a.settingDefault(name), "default"
	}
	source = a.sources[name]
	if home := a.env["HOME"]; home != "" && strings.HasPrefix(source, home+"/") {
		source = "~" + source[len(home):]
	}
	if fallback := a.settingDefault(name); value == "" && fallback != "" {
		return fallback, source + ", empty"
	}
	return value, source
}

// settingDefault returns what upkg uses for a setting that is not set,
// here; "" for none, as for a table's entries, whose defaults are built in.
func (a *app) settingDefault(name string) string {
	switch name {
	case "lists":
		return filepath.Join(a.configDir(), "upkg")
	case "host":
		return systemHostName()
	case "system":
		return system.Detect("", exec.LookPath)
	case "aur_helper":
		if a.system == "arch" {
			if b, ok := a.backend().(interface{ Helper() string }); ok {
				return b.Helper()
			}
		}
	case "columns.ls":
		return lsColumns
	case "columns.find":
		return searchColumns
	case "repology.enabled":
		return "true"
	case "repology.repo":
		if slices.Contains(system.Systems, a.system) {
			return repology.Repo(a.system, a.system, "",
				a.settings.Or("repology.debian", debianRepology),
				a.settings.Or("repology.fedora", fedoraRepology))
		}
	case "repology.debian":
		return debianRepology
	case "repology.fedora":
		return fedoraRepology
	case "cache":
		return defaultCache
	}
	return ui.Defaults[name]
}
