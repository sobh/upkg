package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/ui"
)

// defaultCache is the system-wide cache, which index sync keeps.
const defaultCache = "/var/cache/upkg"

// configDir returns the user's config directory: XDG_CONFIG_HOME, else
// ~/.config.
func (a *app) configDir() string {
	if dir := a.env["XDG_CONFIG_HOME"]; dir != "" {
		return dir
	}
	return filepath.Join(a.env["HOME"], ".config")
}

// columnsFor returns the columns to show: -c, else for human output the
// setting, else the default; else none, so that text and json keep every
// field.
func (a *app) columnsFor(setting, fallback string) string {
	if a.opts.columns != "" {
		return a.opts.columns
	}
	if a.ui.Format == ui.Human {
		if setting != "" {
			return setting
		}
		return fallback
	}
	return ""
}

// render prints a table in the output format, with the columns chosen,
// naming the unknown ones.
func (a *app) render(t output.Table, details bool, columns string) error {
	return a.renderTo(a.ui.Out, t, details, columns)
}

// renderTo renders a table, as render does, to w.
func (a *app) renderTo(w io.Writer, t output.Table, details bool, columns string) error {
	a.addOrigins(t)
	if a.ui.Format == ui.Human {
		t = markOutdated(t)
	}
	if columns != "" {
		names := strings.FieldsFunc(columns, func(r rune) bool { return r == ',' || r == ' ' })
		selected, unknown := output.Select(t, names)
		if len(unknown) > 0 {
			var shown []string
			for _, name := range t.Fields {
				if !strings.HasPrefix(name, "_") {
					shown = append(shown, name)
				}
			}
			fmt.Fprintf(os.Stderr, "upkg: error: No such column: %s; the columns: %s\n",
				strings.Join(unknown, " "), strings.Join(shown, ", "))
		}
		t = selected
	}
	switch a.ui.Format {
	case ui.Text:
		return output.Text(w, t)
	case ui.JSON:
		return output.JSON(w, t)
	}
	t = a.addLinks(t)
	if details {
		return output.Details(w, t, a.ui.Style)
	}
	return output.Human(w, t, a.ui.Style)
}

// done returns the exit code of a rendering.
func (a *app) done(err error) int {
	if err != nil {
		a.ui.Error("%v", err)
		return exitFailed
	}
	return exitOK
}
