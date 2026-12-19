package output

import (
	"strings"
	"unicode"
)

// wide are the ranges of characters a terminal draws two columns wide: CJK,
// Hangul, Japanese kana, fullwidth forms, and emoji.
var wide = [][2]rune{
	{0x1100, 0x115F}, {0x2E80, 0x303E}, {0x3041, 0x33FF}, {0x3400, 0x4DBF},
	{0x4E00, 0x9FFF}, {0xA000, 0xA4CF}, {0xAC00, 0xD7A3}, {0xF900, 0xFAFF},
	{0xFE10, 0xFE19}, {0xFE30, 0xFE6F}, {0xFF00, 0xFF60}, {0xFFE0, 0xFFE6},
	{0x1F300, 0x1FAFF}, {0x20000, 0x3FFFD},
}

// RuneWidth returns the columns a character takes in a terminal: 0 for
// combining marks and format characters, 2 for wide ones, else 1.
func RuneWidth(r rune) int {
	if r < 0x7F {
		return 1
	}
	if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0
	}
	for _, span := range wide {
		if r >= span[0] && r <= span[1] {
			return 2
		}
	}
	return 1
}

// Width returns the columns a text takes in a terminal.
func Width(text string) int {
	columns := 0
	for _, r := range text {
		columns += RuneWidth(r)
	}
	return columns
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
		cut := fits
		if fits < len(runes) && runes[fits] != ' ' && space > 0 {
			cut = space
		}
		lines = append(lines, string(runes[:cut]))
		text = strings.TrimLeft(string(runes[cut:]), " ")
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
