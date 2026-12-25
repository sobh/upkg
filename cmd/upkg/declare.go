package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sobh/upkg/internal/lists"
)

// listTarget is where -H, -l, or --forget declare or forget packages:
// this host's file, a list or another file of lists, or every file.
type listTarget struct {
	host   bool
	list   string
	forget bool
}

// set reports whether a file of lists is named.
func (t listTarget) set() bool { return t.host || t.list != "" || t.forget }

// check reports a usage error: more than one of -H, -l, and --forget.
func (a *app) checkTarget(t listTarget) (int, bool) {
	n := 0
	for _, on := range []bool{t.host, t.list != "", t.forget} {
		if on {
			n++
		}
	}
	if n > 1 {
		return a.usage("-H, -l, and --forget name one file of lists, or every one."), true
	}
	return exitOK, false
}

// declare writes a line for each name to the file -H or -l names, as
// ~NAME with asDeps, unless a line there declares it; a dry run says what
// it would write.
func (a *app) declare(t listTarget, names []string, asDeps bool) int {
	dir := a.listsDir()
	file, err := lists.Target(dir, a.hostName(), t.list)
	if err != nil {
		a.ui.Error("%v", err)
		return exitUsage
	}
	if a.runner.DryRun {
		line := strings.Join(names, " ")
		if asDeps {
			line = "~" + strings.Join(names, " ~")
		}
		if len(names) > 8 {
			line = count(names)
		}
		a.ui.Info("Would declare %s in %s.", line, file)
		return exitOK
	}
	added, err := lists.Add(dir, file, names, asDeps)
	if err != nil {
		a.ui.Error("Cannot write %s: %v", file, err)
		return exitUnsupported
	}
	if len(added) > 0 {
		a.ui.Info("Declared %s in %s.", count(added), file)
	}
	// A list counts only when this host includes it.
	if host, err := lists.HostFile(dir, a.hostName()); err == nil && host != file {
		declared := map[string]bool{}
		if items, err := lists.Declared(dir, host); err == nil {
			for _, item := range items {
				declared[item.Name] = true
			}
		}
		for _, name := range names {
			if !declared[name] {
				a.ui.Info("%s is not in %s: add @%s to it, or use -H.", file, host, t.list)
				break
			}
		}
	}
	return exitOK
}

// count returns a few names joined, or how many there are.
func count(names []string) string {
	if len(names) > 8 {
		return fmt.Sprintf("%d packages", len(names))
	}
	return strings.Join(names, " ")
}

// undeclare takes the lines declaring the names out of the file -H or -l
// names, or with --forget out of every file of lists.
func (a *app) undeclare(t listTarget, names []string) int {
	dir := a.listsDir()
	files := lists.Files(dir)
	if !t.forget {
		file, err := lists.Target(dir, a.hostName(), t.list)
		if err != nil {
			a.ui.Error("%v", err)
			return exitUsage
		}
		files = []string{file}
	}
	if a.runner.DryRun {
		a.ui.Info("Would take %s out of %s.", strings.Join(names, " "), strings.Join(existing(files), " "))
		return exitOK
	}
	changed, err := lists.Remove(files, names)
	if err != nil {
		a.ui.Error("%v", err)
		return exitUnsupported
	}
	if len(changed) > 0 {
		a.ui.Info("Took %s out of %s.", count(names), strings.Join(changed, " "))
	}
	return exitOK
}

// existing returns the files that are there.
func existing(files []string) []string {
	var found []string
	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			found = append(found, f)
		}
	}
	return found
}
