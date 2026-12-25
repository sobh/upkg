// Package lists reads what a host declares: its file in hosts/, else
// hosts/default, a name a line, with lists/ files it includes. A line is
// a package, ~PACKAGE for one to have as a dependency, not as wanted,
// @LIST to include lists/LIST, or -PACKAGE to drop one, whatever included
// it; # starts a comment.
package lists

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Item is a declared package: its name, the file and line that declared
// it, and whether it is to be a dependency, not wanted by name.
type Item struct {
	Name   string
	Source string
	AsDeps bool
}

// HostFile returns a host's file in dir: hosts/HOST, else hosts/default;
// an error names both when neither is there.
func HostFile(dir, host string) (string, error) {
	for _, name := range []string{host, "default"} {
		file := filepath.Join(dir, "hosts", name)
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			return file, nil
		}
	}
	return "", fmt.Errorf("No list for this host: neither %s nor %s.",
		filepath.Join(dir, "hosts", host), filepath.Join(dir, "hosts", "default"))
}

// Declared returns the packages a host file declares, in their order, each
// once, with what it includes and without what it drops; a package
// declared both ways is wanted by name.
func Declared(dir, file string) ([]Item, error) {
	r := reader{dir: dir, seen: map[string]bool{}, dropped: map[string]bool{}}
	if err := r.read(file, nil); err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, item := range r.items {
		if !item.AsDeps {
			wanted[item.Name] = true
		}
	}
	var items []Item
	for _, item := range r.items {
		if r.dropped[item.Name] || r.seen[item.Name] {
			continue
		}
		r.seen[item.Name] = true
		if wanted[item.Name] {
			item.AsDeps = false
		}
		items = append(items, item)
	}
	return items, nil
}

type reader struct {
	dir     string
	items   []Item
	seen    map[string]bool
	dropped map[string]bool
}

// read reads a file, its includes in place; stack is the files being read,
// to catch an include of itself.
func (r *reader) read(file string, stack []string) error {
	for _, f := range stack {
		if f == file {
			return fmt.Errorf("%s includes itself: %s", r.rel(file), strings.Join(r.rels(append(stack, file)), " → "))
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("Cannot read %s.", r.rel(file))
	}
	stack = append(stack, file)
	for n, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		source := fmt.Sprintf("%s:%d", r.rel(file), n+1)
		if len(strings.Fields(line)) > 1 {
			return fmt.Errorf("%s: one name a line: %q", source, line)
		}
		switch {
		case strings.HasPrefix(line, "@"):
			name := line[1:]
			if name == "" || strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
				return fmt.Errorf("%s: @ takes a list's name: %q", source, line)
			}
			if err := r.read(filepath.Join(r.dir, "lists", name), stack); err != nil {
				if strings.HasPrefix(err.Error(), "Cannot read") {
					return fmt.Errorf("%s: no list %s", source, r.rel(filepath.Join(r.dir, "lists", name)))
				}
				return err
			}
		case strings.HasPrefix(line, "~"):
			if line == "~" {
				return fmt.Errorf("%s: ~ takes a package's name", source)
			}
			r.items = append(r.items, Item{Name: line[1:], Source: source, AsDeps: true})
		case strings.HasPrefix(line, "-"):
			if line == "-" {
				return fmt.Errorf("%s: - takes a package's name", source)
			}
			r.dropped[line[1:]] = true
		default:
			r.items = append(r.items, Item{Name: line, Source: source})
		}
	}
	return nil
}

// rel returns a file relative to the lists' directory.
func (r *reader) rel(file string) string {
	if rel, err := filepath.Rel(r.dir, file); err == nil {
		return rel
	}
	return file
}

func (r *reader) rels(files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = r.rel(f)
	}
	return out
}

// Target returns the file -H or -l names: with host, this host's file,
// hosts/HOST; else list, lists/LIST, or a path under dir such as
// hosts/hera. An error names a path that leaves dir.
func Target(dir, host, list string) (string, error) {
	if list == "" {
		return filepath.Join(dir, "hosts", host), nil
	}
	rel := list
	if !strings.Contains(list, "/") {
		rel = filepath.Join("lists", list)
	}
	file := filepath.Join(dir, rel)
	if back, err := filepath.Rel(dir, file); err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is not a file of lists under %s", list, dir)
	}
	return file, nil
}

// Add appends a line declaring each name to a file, as ~NAME with asDeps,
// unless a line there declares it already; it returns the lines it adds.
// A host's file it makes starts from hosts/default, which the host used
// until then.
func Add(dir, file string, names []string, asDeps bool) ([]string, error) {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) && filepath.Base(filepath.Dir(file)) == "hosts" {
		data, err = os.ReadFile(filepath.Join(dir, "hosts", "default"))
		if os.IsNotExist(err) {
			data, err = nil, nil
		}
	} else if os.IsNotExist(err) {
		data, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if name := declares(line); name != "" {
			have[name] = true
		}
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	var added []string
	for _, name := range names {
		if have[name] {
			continue
		}
		have[name] = true
		line := name
		if asDeps {
			line = "~" + name
		}
		text += line + "\n"
		added = append(added, line)
	}
	if len(added) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	return added, os.WriteFile(file, []byte(text), 0o644)
}

// Remove takes the lines that declare the names out of files, as NAME or
// ~NAME, keeping every other line and comment; it returns the files it
// changed.
func Remove(files, names []string) ([]string, error) {
	drop := map[string]bool{}
	for _, name := range names {
		drop[name] = true
	}
	var changed []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var kept []string
		lines := strings.SplitAfter(string(data), "\n")
		for _, line := range lines {
			if !drop[declares(line)] {
				kept = append(kept, line)
			}
		}
		if len(kept) == len(lines) {
			continue
		}
		if err := os.WriteFile(file, []byte(strings.Join(kept, "")), 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, file)
	}
	return changed, nil
}

// Files returns every host file and list in dir.
func Files(dir string) []string {
	var files []string
	for _, sub := range []string{"hosts", "lists"} {
		entries, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, e := range entries {
			if e.Type().IsRegular() {
				files = append(files, filepath.Join(dir, sub, e.Name()))
			}
		}
	}
	return files
}

// declares returns the package a line declares, as NAME or ~NAME; "" for a
// comment, an include, a drop, or a blank line.
func declares(line string) string {
	line, _, _ = strings.Cut(line, "#")
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "~")
	if line == "" || strings.HasPrefix(line, "@") || strings.HasPrefix(line, "-") {
		return ""
	}
	return line
}
