package output

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// terminal measures text as a terminal draws it: CJK, Hangul, kana,
// fullwidth forms, and emoji two columns wide; combining marks none.
// Ambiguous characters are one column, whatever the locale, so that the
// output is the same everywhere.
var terminal = func() *runewidth.Condition {
	condition := runewidth.NewCondition()
	condition.EastAsianWidth = false
	return condition
}()

// RuneWidth returns the columns a character takes in a terminal.
func RuneWidth(r rune) int { return terminal.RuneWidth(r) }

// Width returns the columns a text takes in a terminal.
func Width(text string) int { return terminal.StringWidth(text) }

// Wrap splits text into lines of at most size columns, at spaces when it
// can, else inside a word. It always returns at least one line.
func Wrap(text string, size int) []string {
	if size < 1 {
		size = 1
	}
	var lines []string
	for Width(text) > size {
		runes := []rune(text)
		// The longest start that fits, and the last space in it.
		columns, fits, space := 0, 0, -1
		for i, r := range runes {
			columns += RuneWidth(r)
			if columns > size {
				break
			}
			fits = i + 1
			if r == ' ' {
				space = i
			}
		}
		if fits == 0 {
			fits = 1
		}
		// A wide character alone past size keeps its combining marks.
		for fits < len(runes) && RuneWidth(runes[fits]) == 0 {
			fits++
		}
		cut := fits
		if fits < len(runes) && runes[fits] != ' ' && space > 0 {
			cut = space
		}
		lines = append(lines, string(runes[:cut]))
		text = strings.TrimLeft(string(runes[cut:]), " ")
		// A wide character wider than size leaves nothing after it.
		if text == "" {
			return lines
		}
	}
	return append(lines, text)
}

// pad returns text followed by spaces up to size columns.
func pad(text string, size int) string {
	if gap := size - Width(text); gap > 0 {
		return text + strings.Repeat(" ", gap)
	}
	return text
}
