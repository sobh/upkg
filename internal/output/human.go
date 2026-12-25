package output

import (
	"bufio"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Style is how human output looks.
type Style struct {
	Box     bool              // borders, else plain columns
	Unicode bool              // rounded Unicode borders, else ASCII
	Width   int               // the terminal's columns, 0 when unknown
	Colors  map[string]string // each field's SGR code; nil for no colors
	Head    string            // the header's SGR code
	Key     string            // the details' field names' SGR code
	Zebra   string            // every other row's SGR code, or ""
	Mono    bool              // attributes but no colors, for NO_COLOR: no red versions
	Footer  int               // the header is repeated at the bottom over this many rows
	Labels  map[string]string // header labels by field
	Links   bool              // OSC 8 hyperlinks
	// Icons go before values, beside the words: by field.value, or by field;
	// outdated before an out-of-date version; header.FIELD is a header's,
	// beside its label, or alone where the column is in Alone. nil for none.
	Icons map[string]string
	// TitleIcons puts header icons beside Details' field names.
	TitleIcons bool
	// NarrowNerd is for fonts that draw Nerd Font glyphs within one column,
	// such as Symbols Nerd Font Mono: they need no space after them.
	NarrowNerd bool
	// Alone are the columns whose cells show their icon without the word:
	// the repository's, the system's logo, or the AUR's.
	Alone map[string]bool
	// Heat are the heatmaps' columns, each a ramp of SGR codes from its
	// lowest value to its highest; a value's code is by its place among
	// the table's, and "" leaves its color alone.
	Heat map[string][]string
}

const (
	esc       = "\x1b"
	reset     = esc + "[0m"
	resetFore = esc + "[22;24;39m" // ends a cell's color, keeps a row's shade
	red       = "31"
)

// lines are the border pieces: corners, joins, and sides.
type lines struct {
	topLeft, topJoin, topRight          string
	midLeft, midJoin, midRight          string
	bottomLeft, bottomJoin, bottomRight string
	horizontal, vertical                string
}

func (s Style) lines() lines {
	if s.Unicode {
		return lines{"╭", "┬", "╮", "├", "┼", "┤", "╰", "┴", "╯", "─", "│"}
	}
	return lines{"+", "+", "+", "+", "+", "+", "+", "+", "+", "-", "|"}
}

func (s Style) sgr(code, text string) string {
	if s.Colors == nil || code == "" || text == "" {
		return text
	}
	return esc + "[" + code + "m" + text + resetFore
}

// paint colors a cell's text by its field and value, FIELD.VALUE's color
// winning over FIELD's, as apply's actions each have their own; installed
// is dimmed when no.
func (s Style) paint(field, value, text string) string {
	if s.Colors == nil || value == "" {
		return text
	}
	code, byValue := s.Colors[field+"."+value]
	if !byValue {
		code = s.Colors[field]
	}
	switch {
	case byValue:
	case field == "installed" && value == "no":
		code = "2"
	case code == "" && signed(value, '+'):
		code = s.Colors["grows"]
	case code == "" && signed(value, '-'):
		code = s.Colors["shrinks"]
	}
	return s.sgr(code, text)
}

// signed reports whether a value is a change by sign, such as +2.00 MiB.
func signed(value string, sign byte) bool {
	return len(value) > 1 && value[0] == sign && value[1] >= '0' && value[1] <= '9'
}

func (s Style) link(url, text string) string {
	if !s.Links || url == "" {
		return text
	}
	return esc + "]8;;" + url + esc + `\` + text + esc + "]8;;" + esc + `\`
}

// decorate colors and links a row's cell: the name to its _url, the version
// to its _src and red when _outdated, the repository to its _pkg; heat is
// its heatmap's code, over its field's color.
func (s Style) decorate(t Table, row []string, i int, field, text, heat string) string {
	value := cell(row, i)
	text = s.withIcon(t, row, i, text, func(text string) string {
		switch {
		case field == "version" && t.Get(row, "_outdated") != "" && s.Colors != nil && !s.Mono:
			return esc + "[" + red + "m" + text + esc + "[39m"
		case heat != "":
			return s.sgr(heat, text)
		}
		return s.paint(field, value, text)
	})
	switch field {
	case "name", "id", "package":
		if i == keyIndex(t) {
			text = s.link(t.Get(row, "_url"), text)
		}
	case "version":
		text = s.link(t.Get(row, "_src"), text)
	case "repository", "origin":
		text = s.link(t.Get(row, "_pkg"), text)
	}
	return text
}

// heat returns each row's heatmap codes, by field position: a value's
// place among the column's different values, not its size, so a few
// outliers don't wash out the rest, picks its step of the ramp; the lowest
// takes the first, the highest the last. A column of fewer than two
// different numbers has none.
func (s Style) heat(t Table) [][]string {
	if s.Colors == nil || len(s.Heat) == 0 {
		return nil
	}
	codes := make([][]string, len(t.Rows))
	for r := range codes {
		codes[r] = make([]string, len(t.Fields))
	}
	for i, field := range t.Fields {
		ramp := s.Heat[field]
		if len(ramp) == 0 {
			continue
		}
		var sorted []float64
		numbers := make([]float64, len(t.Rows))
		for r, row := range t.Rows {
			numbers[r] = math.NaN()
			if n, ok := number(cell(row, i)); ok {
				numbers[r] = n
				sorted = append(sorted, n)
			}
		}
		sort.Float64s(sorted)
		sorted = slices.Compact(sorted)
		if len(sorted) < 2 {
			continue
		}
		last := float64(len(sorted) - 1)
		for r, n := range numbers {
			if !math.IsNaN(n) {
				place := float64(sort.SearchFloat64s(sorted, n)) / last
				codes[r][i] = ramp[int(math.Round(place*float64(len(ramp)-1)))]
			}
		}
	}
	return codes
}

// number reads a heatmap's value: a count, or a share such as 58.07%;
// changes, such as +2.00 MiB, and sizes in units are not.
func number(value string) (float64, bool) {
	if value == "" || value[0] == '+' || value[0] == '-' {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

// text returns a row's cell as shown: readable, after its icon.
func (s Style) text(t Table, row []string, i int) string {
	field, value := t.Fields[i], cell(row, i)
	text := Readable(field, value)
	_, icon := s.icon(t, row, i)
	switch {
	case icon == "":
		return text
	case s.Alone[field]:
		return s.roomy(icon)
	}
	return s.roomy(icon) + " " + text
}

// icon returns a cell's icon and its key: field.value's, else the field's;
// "" for none.
func (s Style) icon(t Table, row []string, i int) (key, icon string) {
	field, value := t.Fields[i], cell(row, i)
	if s.Icons == nil || value == "" {
		return "", ""
	}
	key = field + "." + value
	icon, ok := s.Icons[key]
	switch {
	case field == "version" && t.Get(row, "_outdated") != "":
		key, icon, ok = s.outdatedIcon(t.Get(row, "_outdated"))
	case field == "version" && t.index("_outdated") >= 0 && installed(t, row):
		// Checked, and nothing to update.
		key = "outdated.none"
		icon, ok = s.Icons[key]
	case field == "outdated":
		key, icon, ok = s.outdatedIcon(value)
	}
	if !ok {
		key, icon = field, s.Icons[field]
	}
	return key, icon
}

// withIcon colors a cell's text with color, but its icon, at its start,
// with the icon's own color, icon.KEY, where it has one.
func (s Style) withIcon(t Table, row []string, i int, text string, color func(string) string) string {
	key, icon := s.icon(t, row, i)
	code := s.Colors["icon."+key]
	switch {
	case icon == "" || code == "":
		return color(text)
	case text == s.roomy(icon):
		return s.sgr(code, icon) + strings.TrimPrefix(text, icon)
	case strings.HasPrefix(text, s.roomy(icon)+" "):
		return s.sgr(code, icon) + strings.TrimPrefix(s.roomy(icon), icon) + " " + color(text[len(s.roomy(icon))+1:])
	}
	return color(text)
}

// installed reports whether a row's package is installed: as its installed
// field says; else, in apply's plan, unless it is to be installed or not
// found; else, as in ls, it is.
func installed(t Table, row []string) bool {
	if t.index("installed") >= 0 {
		return t.Get(row, "installed") == "yes"
	}
	switch t.Get(row, "action") {
	case "install", "install-dep", "absent", "ambiguous", "unknown":
		return false
	}
	return true
}

// outdatedIcon returns an out-of-date package's icon: outdated.update's
// when a newer version can be installed, flagged or not, else its reason's,
// such as outdated.flagged's, else outdated's.
func (s Style) outdatedIcon(outdated string) (key, icon string, ok bool) {
	reasons := strings.Split(outdated, ",")
	if slices.Contains(reasons, "update") {
		reasons = []string{"update"}
	}
	for _, reason := range reasons {
		if icon, ok := s.Icons["outdated."+reason]; ok {
			return "outdated." + reason, icon, true
		}
	}
	icon, ok = s.Icons["outdated"]
	return "outdated", icon, ok
}

// keyIndex returns the first name, id, or package field, or -1.
func keyIndex(t Table) int {
	for i, name := range t.Fields {
		if name == "name" || name == "id" || name == "package" {
			return i
		}
	}
	return -1
}

// label returns a column's header: its icon beside its label, or alone
// where its cells' icons are.
func (s Style) label(field string) string {
	label, ok := s.Labels[field]
	if !ok {
		label = field
	}
	label = strings.ToUpper(label)
	icon := s.Icons["header."+field]
	switch {
	case icon == "":
		return label
	case s.Alone[field]:
		return s.roomy(icon)
	}
	return s.roomy(icon) + " " + label
}

// roomy returns an icon with a space after a Nerd Font glyph, which
// Unicode leaves in its private use areas, one column wide, but which Nerd
// Fonts draw wider, over the column after: so it reaches neither a border
// nor the word beside it; but not where they fit one column, NarrowNerd.
func (s Style) roomy(icon string) string {
	if s.NarrowNerd {
		return icon
	}
	runes := []rune(icon)
	if r := runes[len(runes)-1]; r >= 0xe000 && r <= 0xf8ff || r >= 0xf0000 && r <= 0x10fffd {
		return icon + " "
	}
	return icon
}

// titles are fields' titles in Details where they are not the field's
// words, its underscores spaces, each capitalized.
var titles = map[string]string{"url": "URL", "aur_votes": "AUR Votes", "aur_popularity": "AUR Popularity",
	"depends": "Dependencies"}

// title returns a field's name in Details: its title, Version for
// version, Arch Installs for arch_installs, as people read it, after its
// header icon with TitleIcons.
func (s Style) title(field string) string {
	title, ok := titles[field]
	if !ok {
		words := strings.Split(field, "_")
		for i, w := range words {
			if w != "" {
				words[i] = strings.ToUpper(w[:1]) + w[1:]
			}
		}
		title = strings.Join(words, " ")
	}
	if icon := s.Icons["header."+field]; icon != "" && s.TitleIcons {
		return s.roomy(icon) + " " + title
	}
	return title
}

// fullLabel returns a column's header with its label, its icon beside it,
// as if the column were not in Alone.
func (s Style) fullLabel(field string) string {
	s.Alone = nil
	return s.label(field)
}

// Human writes a table: a header, aligned columns, every other row shaded,
// fitted to the terminal by wrapping the description, then the widest
// column; the header again at the bottom, over Footer rows.
func Human(w io.Writer, t Table, s Style) error {
	out := bufio.NewWriter(w)
	if len(t.Rows) == 0 {
		return out.Flush()
	}
	var columns []int // the visible fields' positions
	for i, name := range t.Fields {
		if !hidden(name) {
			columns = append(columns, i)
		}
	}
	n := len(columns)
	header := make([]string, n)
	widths := make([]int, n)
	least := make([]int, n)
	shown := make([][]string, len(t.Rows))
	for c, i := range columns {
		header[c] = s.label(t.Fields[i])
		widths[c] = Width(header[c])
		least[c] = widths[c]
	}
	for r, row := range t.Rows {
		shown[r] = make([]string, n)
		for c, i := range columns {
			shown[r][c] = s.text(t, row, i)
			if t.Fields[i] == "size" && strings.HasSuffix(shown[r][c], " B") {
				// Bytes' unit as wide as KiB's, so that right-aligned
				// sizes' numbers end in one column.
				shown[r][c] += "  "
				shown[r][c] = strings.TrimSuffix(shown[r][c], " B  ") + "   B"
			}
			widths[c] = max(widths[c], Width(shown[r][c]))
		}
	}
	// A header that is its icon alone has its label back where that does
	// not widen its column, as over a value without an icon.
	for c, i := range columns {
		if full := s.fullLabel(t.Fields[i]); full != header[c] && Width(full) <= widths[c] {
			header[c] = full
			least[c] = Width(full)
		}
	}
	fit(t, columns, widths, least, s)
	heat := s.heat(t)

	b := s.lines()
	rule := func(left, join, right string) string {
		var line strings.Builder
		line.WriteString(left)
		for c, width := range widths {
			line.WriteString(strings.Repeat(b.horizontal, width+2))
			if c < n-1 {
				line.WriteString(join)
			} else {
				line.WriteString(right)
			}
		}
		return line.String()
	}

	emit := func(line string) {
		out.WriteString(line)
		out.WriteByte('\n')
	}
	var headerLines []string
	if s.Box {
		emit(rule(b.topLeft, b.topJoin, b.topRight))
	}
	rows := append([][]string{header}, shown...)
	for r, values := range rows {
		isHeader := r == 0
		shaded := !isHeader && r%2 == 0 && s.Zebra != "" && s.Colors != nil
		pieces := make([][]string, n)
		height := 1
		for c := range values {
			pieces[c] = Wrap(values[c], widths[c])
			height = max(height, len(pieces[c]))
		}
		for k := 0; k < height; k++ {
			var line strings.Builder
			for c := range values {
				text := ""
				if k < len(pieces[c]) {
					text = pieces[c][k]
				}
				plain := text
				if !isHeader && text != "" {
					code := ""
					if heat != nil {
						code = heat[r-1][columns[c]]
					}
					text = s.decorate(t, t.Rows[r-1], columns[c], t.Fields[columns[c]], text, code)
				}
				// Pad every cell in a box; else all but the last, and the
				// last on shaded rows and the header, so styles span. Sizes
				// are right-aligned, so that their numbers line up.
				padding := strings.Repeat(" ", max(0, widths[c]-Width(plain)))
				switch {
				case rightAligned[t.Fields[columns[c]]]:
					text = padding + text
				case s.Box || c < n-1 || shaded || (isHeader && s.Head != "" && s.Colors != nil):
					text += padding
				}
				if isHeader && s.Box && s.Colors != nil && s.Head != "" {
					text = esc + "[" + s.Head + "m" + text + reset
				}
				if s.Box {
					line.WriteString(" " + text + " ")
					if c < n-1 {
						line.WriteString(b.vertical)
					}
				} else {
					line.WriteString(text)
					if c < n-1 {
						line.WriteString("  ")
					}
				}
			}
			text := line.String()
			switch {
			case s.Box && isHeader:
				text = b.vertical + text + b.vertical
			case s.Box && shaded:
				text = b.vertical + esc + "[" + s.Zebra + "m" + text + reset + b.vertical
			case s.Box:
				text = b.vertical + text + b.vertical
			case isHeader && s.Colors != nil && s.Head != "":
				text = esc + "[" + s.Head + "m" + text + reset
			case shaded:
				text = esc + "[" + s.Zebra + "m" + text + reset
			}
			emit(text)
			if isHeader {
				headerLines = append(headerLines, text)
			}
		}
		if isHeader && s.Box {
			emit(rule(b.midLeft, b.midJoin, b.midRight))
		}
	}
	// The header again at the bottom, where a long list ends, above the
	// prompt.
	if len(t.Rows) > s.Footer {
		if s.Box {
			emit(rule(b.midLeft, b.midJoin, b.midRight))
		}
		for _, line := range headerLines {
			emit(line)
		}
	}
	if s.Box {
		emit(rule(b.bottomLeft, b.bottomJoin, b.bottomRight))
	}
	return out.Flush()
}

// rightAligned are the columns aligned right, numbers whose digits line up;
// not version, whose parts are not a number's.
var rightAligned = map[string]bool{"size": true, "rank": true, "worth": true, "aur_votes": true,
	"aur_popularity": true, "arch_installs": true, "debian_installs": true}

// fit shrinks the columns to the terminal: the description, else the last
// column, down to 20 columns, then the widest, one column at a time, never
// below its header.
func fit(t Table, columns, widths, least []int, s Style) {
	if s.Width <= 0 {
		return
	}
	n := len(widths)
	total := -2
	gap := 2
	if s.Box {
		total, gap = 1, 3
	}
	for _, width := range widths {
		total += width + gap
	}
	free := n - 1
	for c, i := range columns {
		if t.Fields[i] == "description" {
			free = c
		}
	}
	floor := max(least[free], 20)
	for total > s.Width && widths[free] > floor {
		widths[free]--
		total--
	}
	for total > s.Width {
		widest := -1
		for c := range widths {
			if widths[c] > least[c] && (widest < 0 || widths[c] > widths[widest]) {
				widest = c
			}
		}
		if widest < 0 {
			return
		}
		widths[widest]--
		total--
	}
}

// Details writes a block per record: in a box, its first field as the
// title, linked to its url or source, then the others beside their names,
// long values wrapped; empty fields are left out.
func Details(w io.Writer, t Table, s Style) error {
	// A field a line has room for its words: icons stand alone in tables.
	s.Alone = nil
	out := bufio.NewWriter(w)
	var columns []int
	nameWidth := 0
	for i, name := range t.Fields {
		if !hidden(name) {
			columns = append(columns, i)
			if i > 0 {
				nameWidth = max(nameWidth, Width(s.title(name)))
			}
		}
	}
	if len(columns) == 0 {
		return out.Flush()
	}
	valueWidth, titleWidth := 0, 0
	for _, row := range t.Rows {
		titleWidth = max(titleWidth, Width(s.text(t, row, columns[0])))
		for _, i := range columns[1:] {
			valueWidth = max(valueWidth, Width(s.text(t, row, i)))
		}
	}
	valueWidth = max(valueWidth, titleWidth-nameWidth-3)
	if s.Width > 0 && nameWidth+valueWidth+7 > s.Width {
		valueWidth = s.Width - nameWidth - 7
	}
	valueWidth = max(valueWidth, 20)
	b := s.lines()
	key := func(text string) string { return s.sgr(s.Key, text) }

	for r, row := range t.Rows {
		if r > 0 {
			out.WriteString("\n")
		}
		titleField := t.Fields[columns[0]]
		title := s.text(t, row, columns[0])
		url := t.Get(row, "url")
		if url == "" {
			url = t.Get(row, "source")
		}
		styled := s.link(url, s.paint(titleField, cell(row, columns[0]), s.sgr("1", title)))
		value := func(i int, text string) string {
			field := t.Fields[i]
			text = s.withIcon(t, row, i, text, func(text string) string {
				if (field == "version" || field == "outdated") && t.Get(row, "_outdated") != "" && s.Colors != nil && !s.Mono {
					return esc + "[" + red + "m" + text + esc + "[39m"
				}
				return s.paint(field, cell(row, i), text)
			})
			switch field {
			case "version":
				text = s.link(t.Get(row, "source"), text)
			case "repository":
				text = s.link(t.Get(row, "_pkg"), text)
			}
			return text
		}
		// Every other field is shaded, as every other row of a table.
		shown := 0
		shade := func(text string) string {
			if shown%2 == 0 && s.Zebra != "" && s.Colors != nil {
				return esc + "[" + s.Zebra + "m" + text + reset
			}
			return text
		}
		if !s.Box {
			out.WriteString(styled + "\n")
			for _, i := range columns[1:] {
				if cell(row, i) == "" {
					continue
				}
				shown++
				text := s.text(t, row, i)
				out.WriteString(shade("  "+key(pad(s.title(t.Fields[i]), nameWidth))+"  "+value(i, text)+
					strings.Repeat(" ", max(0, valueWidth-Width(text)))) + "\n")
			}
			continue
		}
		inner := nameWidth + valueWidth + 5
		out.WriteString(b.topLeft + strings.Repeat(b.horizontal, inner) + b.topRight + "\n")
		out.WriteString(b.vertical + " " + styled + strings.Repeat(" ", max(0, inner-2-Width(title))) + " " + b.vertical + "\n")
		out.WriteString(b.midLeft + strings.Repeat(b.horizontal, nameWidth+2) + b.topJoin +
			strings.Repeat(b.horizontal, valueWidth+2) + b.midRight + "\n")
		for _, i := range columns[1:] {
			if cell(row, i) == "" {
				continue
			}
			shown++
			for k, piece := range Wrap(s.text(t, row, i), valueWidth) {
				name := ""
				if k == 0 {
					name = s.title(t.Fields[i])
				}
				out.WriteString(b.vertical + shade(" "+key(pad(name, nameWidth))+" "+b.vertical+" "+
					value(i, piece)+strings.Repeat(" ", max(0, valueWidth-Width(piece)))+" ") + b.vertical + "\n")
			}
		}
		out.WriteString(b.bottomLeft + strings.Repeat(b.horizontal, nameWidth+2) + b.bottomJoin +
			strings.Repeat(b.horizontal, valueWidth+2) + b.bottomRight + "\n")
	}
	return out.Flush()
}
