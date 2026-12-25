package output

import (
	"sort"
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

// UnicodeWidth returns the columns Unicode's widths give a text, as upkg
// counts it unmeasured.
func UnicodeWidth(text string) int { return terminal.StringWidth(text) }

// measured are the texts, icons, this terminal moves the cursor otherwise
// for than Unicode's widths say, longest first, with the columns it moves.
var measured []measuredWidth

type measuredWidth struct {
	text  string
	width int
}

// SetMeasured sets the widths the terminal was measured to give texts, so
// that Width counts them so; those it gives as Unicode does are left out.
func SetMeasured(widths map[string]int) {
	measured = nil
	for text, width := range widths {
		if width != terminal.StringWidth(text) {
			measured = append(measured, measuredWidth{text, width})
		}
	}
	sort.Slice(measured, func(i, j int) bool { return len(measured[i].text) > len(measured[j].text) })
}

// Width returns the columns a text takes in a terminal: as measured, for
// the texts SetMeasured has, longest first, so that ⛩️ is not counted as
// ⛩ too.
func Width(text string) int {
	width := terminal.StringWidth(text)
	for _, m := range measured {
		if n := strings.Count(text, m.text); n > 0 {
			width += n * (m.width - terminal.StringWidth(m.text))
			text = strings.ReplaceAll(text, m.text, "")
		}
	}
	return width
}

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
