// Package lists reads what a host declares: its file in hosts/, else
// hosts/default, a name a line, with lists/ files it includes. A line is
// a package, @LIST to include lists/LIST, or -PACKAGE to drop one,
// whatever included it; # starts a comment.
package lists

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Item is a declared package: its name, and the file and line that
// declared it.
type Item struct {
	Name   string
	Source string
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
// once, with what it includes and without what it drops.
func Declared(dir, file string) ([]Item, error) {
	r := reader{dir: dir, seen: map[string]bool{}, dropped: map[string]bool{}}
	if err := r.read(file, nil); err != nil {
		return nil, err
	}
	var items []Item
	for _, item := range r.items {
		if !r.dropped[item.Name] && !r.seen[item.Name] {
			r.seen[item.Name] = true
			items = append(items, item)
		}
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
