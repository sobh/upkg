// Package output prints records, rows of named fields, as human tables and
// boxes, tab-separated text, or json.
package output

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Table is records with the same fields. Fields whose names start with _
// are hidden: they carry links and states for human output.
type Table struct {
	Fields []string
	Rows   [][]string
}

// Get returns a row's value of a field, or "".
func (t Table) Get(row []string, field string) string {
	for i, name := range t.Fields {
		if name == field && i < len(row) {
			return row[i]
		}
	}
	return ""
}

// index returns a field's position, or -1.
func (t Table) index(field string) int {
	for i, name := range t.Fields {
		if name == field {
			return i
		}
	}
	return -1
}

// cell returns a row's value at a position, or "" past its end.
func cell(row []string, i int) string {
	if i >= 0 && i < len(row) {
		return row[i]
	}
	return ""
}

func hidden(field string) bool { return strings.HasPrefix(field, "_") }

// Select keeps the named fields, in that order, and the hidden ones; it
// returns the names that are not fields. With no known names, it keeps all.
func Select(t Table, names []string) (Table, []string) {
	var keep []int
	var unknown []string
	for _, name := range names {
		if name == "" {
			continue
		}
		if i := t.index(name); i >= 0 {
			keep = append(keep, i)
		} else {
			unknown = append(unknown, name)
		}
	}
	if len(keep) == 0 {
		return t, unknown
	}
	for i, name := range t.Fields {
		if hidden(name) {
			keep = append(keep, i)
		}
	}
	selected := Table{Fields: make([]string, len(keep))}
	for j, i := range keep {
		selected.Fields[j] = t.Fields[i]
	}
	for _, row := range t.Rows {
		picked := make([]string, len(keep))
		for j, i := range keep {
			picked[j] = cell(row, i)
		}
		selected.Rows = append(selected.Rows, picked)
	}
	return selected, unknown
}

// visible returns the table without its hidden fields.
func visible(t Table) Table {
	var keep []int
	out := Table{}
	for i, name := range t.Fields {
		if !hidden(name) {
			keep = append(keep, i)
			out.Fields = append(out.Fields, name)
		}
	}
	for _, row := range t.Rows {
		picked := make([]string, len(keep))
		for j, i := range keep {
			picked[j] = cell(row, i)
		}
		out.Rows = append(out.Rows, picked)
	}
	return out
}

// Text writes the visible fields tab-separated, a record a line, without a
// header.
func Text(w io.Writer, t Table) error {
	out := bufio.NewWriter(w)
	shown := visible(t)
	for _, row := range shown.Rows {
		out.WriteString(strings.Join(row, "\t"))
		out.WriteByte('\n')
	}
	return out.Flush()
}

// JSON writes an array of objects named by the visible fields, in their
// order.
func JSON(w io.Writer, t Table) error {
	out := bufio.NewWriter(w)
	shown := visible(t)
	out.WriteString("[")
	for r, row := range shown.Rows {
		if r > 0 {
			out.WriteString(",")
		}
		out.WriteString("\n  {")
		for i, name := range shown.Fields {
			if i > 0 {
				out.WriteString(",")
			}
			key, _ := json.Marshal(name)
			value, _ := json.Marshal(cell(row, i))
			fmt.Fprintf(out, "\n    %s: %s", key, value)
		}
		out.WriteString("\n  }")
	}
	if len(shown.Rows) > 0 {
		out.WriteString("\n")
	}
	out.WriteString("]\n")
	return out.Flush()
}
