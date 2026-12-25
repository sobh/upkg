// Package pkgmap reads and writes packages.map: what each package is
// called on every system, a line a package, so that one name in a list
// means the same package on every host. upkg fills it from Repology; the
// user settles what Repology cannot, and pins choices with !.
//
//	# a comment
//	delta  repology=git-delta arch=git-delta void=delta debian=git-delta fedora=git-delta openbsd=delta
//	code!  arch=code void=vscode debian=- fedora=- openbsd=-
//
// The first word is the id; then repology=PROJECT, and SYSTEM=PACKAGES for
// arch, aur, void, debian, fedora, and openbsd, in that order: a package,
// several to install together separated by commas, or - for none there. A
// system left out is not resolved yet. ! after the id pins the line, after
// a value that field: upkg never changes them.
package pkgmap

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Systems are the systems a line names packages for, in their order.
var Systems = []string{"arch", "aur", "void", "debian", "fedora", "openbsd"}

// Value is a system's packages: none resolved yet, none there (Absent),
// or Names; Pinned when the user chose it.
type Value struct {
	Names  []string
	Absent bool
	Pinned bool
}

// Resolved reports whether the value says something: packages, or none.
func (v Value) Resolved() bool { return v.Absent || len(v.Names) > 0 }

func (v Value) String() string {
	s := "-"
	if !v.Absent {
		s = strings.Join(v.Names, ",")
	}
	if v.Pinned {
		s += "!"
	}
	return s
}

// Entry is a line: a package's id, its Repology project, and its
// packages on each system; the comment lines before it, and its own.
type Entry struct {
	ID       string
	Pinned   bool
	Repology string
	Systems  map[string]Value
	Comments []string // the comment lines before it
	Trailing string   // its own comment, without #
}

// Get returns a system's value.
func (e *Entry) Get(system string) Value { return e.Systems[system] }

// Set sets a system's value, unless the line or the field is pinned; it
// reports whether it changed.
func (e *Entry) Set(system string, v Value) bool {
	old := e.Systems[system]
	if e.Pinned || old.Pinned {
		return false
	}
	if old.String() == v.String() {
		return false
	}
	e.Systems[system] = v
	return true
}

// Names returns every package the line names, on any system.
func (e *Entry) Names() []string {
	var names []string
	for _, system := range Systems {
		names = append(names, e.Systems[system].Names...)
	}
	return names
}

// String returns the line, its fields in their order.
func (e *Entry) String() string {
	var b strings.Builder
	b.WriteString(e.ID)
	if e.Pinned {
		b.WriteString("!")
	}
	if e.Repology != "" {
		b.WriteString(" repology=" + e.Repology)
	}
	for _, system := range Systems {
		if v, ok := e.Systems[system]; ok && v.Resolved() {
			b.WriteString(" " + system + "=" + v.String())
		}
	}
	if e.Trailing != "" {
		b.WriteString("  # " + e.Trailing)
	}
	return b.String()
}

// Map is packages.map: its header, the comment lines before its first
// line, which stays first; its lines, by id; and the comment lines after
// the last one.
type Map struct {
	Head    []string
	entries map[string]*Entry
	Tail    []string
}

// New returns an empty map.
func New() *Map { return &Map{entries: map[string]*Entry{}} }

// Read reads a map file; a missing one is empty.
func Read(file string) (*Map, error) {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(data), file)
}

// Parse reads a map's text; file names it in errors.
func Parse(text, file string) (*Map, error) {
	m := New()
	var comments []string
	for n, line := range strings.Split(text, "\n") {
		where := fmt.Sprintf("%s:%d", file, n+1)
		body, trailing, _ := strings.Cut(line, "#")
		body = strings.TrimSpace(body)
		if body == "" {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				comments = append(comments, strings.TrimSpace(line))
			}
			continue
		}
		if len(m.entries) == 0 && m.Head == nil {
			m.Head, comments = comments, nil
		}
		words := strings.Fields(body)
		e := &Entry{Systems: map[string]Value{}, Comments: comments, Trailing: strings.TrimSpace(trailing)}
		comments = nil
		e.ID, e.Pinned = strings.CutSuffix(words[0], "!")
		if e.ID == "" || strings.Contains(e.ID, "=") {
			return nil, fmt.Errorf("%s: a line starts with its id: %q", where, words[0])
		}
		if _, seen := m.entries[e.ID]; seen {
			return nil, fmt.Errorf("%s: %s is on another line too", where, e.ID)
		}
		for _, word := range words[1:] {
			key, value, ok := strings.Cut(word, "=")
			if !ok || value == "" {
				return nil, fmt.Errorf("%s: %q is not FIELD=VALUE", where, word)
			}
			if key == "repology" {
				e.Repology = value
				continue
			}
			if !known(key) {
				return nil, fmt.Errorf("%s: unknown field %q: repology, or a system: %s", where, key, strings.Join(Systems, ", "))
			}
			var v Value
			value, v.Pinned = strings.CutSuffix(value, "!")
			if value == "-" {
				v.Absent = true
			} else {
				v.Names = strings.Split(value, ",")
			}
			e.Systems[key] = v
		}
		m.entries[e.ID] = e
	}
	m.Tail = comments
	return m, nil
}

func known(system string) bool {
	for _, s := range Systems {
		if s == system {
			return true
		}
	}
	return false
}

// Entries returns the lines, by id.
func (m *Map) Entries() []*Entry {
	ids := make([]string, 0, len(m.entries))
	for id := range m.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]*Entry, len(ids))
	for i, id := range ids {
		entries[i] = m.entries[id]
	}
	return entries
}

// Add adds a line; it replaces one with its id.
func (m *Map) Add(e *Entry) {
	if e.Systems == nil {
		e.Systems = map[string]Value{}
	}
	m.entries[e.ID] = e
}

// Find returns the line of a name: the one with that id, else one that
// names it as a system's package, else the only one whose project it is;
// nil when none does. A renamed id is still found by its packages or its
// project; a project split into several packages, such as zsh and
// zsh-doc, has a line for each, and finds none of them by itself.
func (m *Map) Find(name string) *Entry {
	if e, ok := m.entries[name]; ok {
		return e
	}
	entries := m.Entries()
	for _, e := range entries {
		for _, n := range e.Names() {
			if n == name {
				return e
			}
		}
	}
	var found *Entry
	for _, e := range entries {
		if e.Repology == name {
			if found != nil {
				return nil
			}
			found = e
		}
	}
	return found
}

// Text returns the map's text: its lines by id, each after its comments.
func (m *Map) Text() string {
	var b strings.Builder
	for _, c := range m.Head {
		b.WriteString(c + "\n")
	}
	for _, e := range m.Entries() {
		for _, c := range e.Comments {
			b.WriteString(c + "\n")
		}
		b.WriteString(e.String() + "\n")
	}
	for _, c := range m.Tail {
		b.WriteString(c + "\n")
	}
	return b.String()
}

// Write writes the map to a file, whole, then renames it into place.
func (m *Map) Write(file string) error {
	part := file + ".part"
	if err := os.WriteFile(part, []byte(m.Text()), 0o644); err != nil {
		return err
	}
	return os.Rename(part, file)
}
