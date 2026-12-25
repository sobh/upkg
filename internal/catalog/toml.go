package catalog

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Ext is the extension of a package file.
const Ext = ".toml"

// ID returns a package file's id: its name, without Ext.
func ID(file string) string {
	return strings.TrimSuffix(filepath.Base(file), Ext)
}

// File returns an id's package file in a directory.
func File(dir, id string) string {
	return filepath.Join(dir, id+Ext)
}

// PackageFiles returns a directory's package files, the regular files
// named *.toml, in id order: bat.toml before bat-extras.toml, which a
// name order would put first.
func PackageFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if !strings.HasSuffix(entry.Name(), Ext) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			files = append(files, path)
		}
	}
	sort.Slice(files, func(i, j int) bool { return ID(files[i]) < ID(files[j]) })
	return files
}

// Parse reads a package file's fields, as decodeTOML reads them.
func Parse(file string) (map[string]string, error) {
	values, _, err := decodeTOML(file)
	return values, err
}

// kind is what a field holds in a TOML package file.
type kind int

const (
	text   kind = iota // a string
	list               // an array of strings, read joined with ", "
	names              // a name, or an array of names, read joined with spaces
	number             // an integer
)

var kinds = map[string]kind{
	"tags": list, "groups": list,
	"size": number, "loc": number, "stars": number, "rank": number,
	"arch": names, "aur": names, "void": names, "debian": names,
	"fedora": names, "openbsd": names,
}

func (k kind) String() string {
	return [...]string{"a string", "an array of strings",
		"a name or an array of names", "an integer"}[k]
}

// decodeTOML reads a package file's fields as the rest of upkg reads
// them, as text, and the problems catalog check prints: unknown fields,
// values of the wrong kind, which it leaves out, items of tags or groups
// that are not one word, and tabs or line breaks, which become spaces.
func decodeTOML(file string) (map[string]string, []string, error) {
	var raw map[string]any
	if _, err := toml.DecodeFile(file, &raw); err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	values := map[string]string{}
	var problems []string
	for _, key := range keys {
		if !slices.Contains(Fields, key) {
			problems = append(problems, fmt.Sprintf("unknown field \"%s\"", key))
			continue
		}
		value, ok := flatten(kinds[key], raw[key])
		if !ok {
			problems = append(problems, fmt.Sprintf("\"%s\" is not %s", key, kinds[key]))
			continue
		}
		if kinds[key] == list {
			for _, item := range raw[key].([]any) {
				if word := item.(string); word == "" || strings.ContainsAny(word, " \t,") {
					problems = append(problems, fmt.Sprintf("\"%s\" has %q: one word per item", key, word))
				}
			}
		}
		if strings.ContainsAny(value, "\t\n\r") {
			problems = append(problems, fmt.Sprintf("a tab or line break in \"%s\"", key))
			value = strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ").Replace(value)
		}
		values[key] = value
	}
	return values, problems, nil
}

// flatten returns a value of a kind as text, and whether it is of it.
func flatten(k kind, value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, k == text || k == names
	case int64:
		return strconv.FormatInt(v, 10), k == number
	case []any:
		if k != list && k != names {
			return "", false
		}
		items := make([]string, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return "", false
			}
			items[i] = s
		}
		if k == list {
			return strings.Join(items, ", "), true
		}
		return strings.Join(items, " "), true
	}
	return "", false
}

// Line returns a field's line in a TOML package file, from its value as
// text: an integer, an array split at commas, names split at spaces (one
// name stays a string), or a string.
func Line(field, value string) (string, error) {
	var typed any = value
	switch kinds[field] {
	case number:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", fmt.Errorf("\"%s\" is not an integer: %s", field, value)
		}
		typed = n
	case list:
		items := []string{}
		for item := range strings.SplitSeq(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				items = append(items, item)
			}
		}
		typed = items
	case names:
		if items := strings.Fields(value); len(items) != 1 {
			typed = items
		}
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(map[string]any{field: typed}); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
