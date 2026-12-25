package color

import (
	"strings"
	"testing"
)

func TestSGR(t *testing.T) {
	for _, c := range []struct {
		spec                     string
		truecolor, palette, base string
	}{
		{"bold magenta", "1;35", "1;35", "1;35"},
		{"bright-blue", "94", "94", "94"},
		{"dim", "2", "2", "2"},
		{"underline bg red", "4;41", "4;41", "4;41"},
		{"#c678dd", "38;2;198;120;221", "38;5;176", "35"},
		{"bold #fff bg #000", "1;38;2;255;255;255;48;2;0;0;0", "1;38;5;231;48;5;16", "1;97;40"},
		{"bg color236", "48;5;236", "48;5;236", "100"},
		{"color208", "38;5;208", "38;5;208", "91"},
		{"color3", "33", "33", "33"},
		{"1;4;34", "1;4;34", "1;4;34", "1;4;34"}, // an SGR code as it is
		{"", "", "", ""},
	} {
		s, err := Parse(c.spec)
		if err != nil {
			t.Errorf("%q: %v", c.spec, err)
			continue
		}
		for depth, want := range map[Depth]string{TrueColor: c.truecolor, Palette: c.palette, Basic: c.base} {
			if got := s.SGR(depth); got != want {
				t.Errorf("%q at %s: %q, want %q", c.spec, depth, got, want)
			}
		}
	}
	if s, _ := Parse("bold red"); s.SGR(None) != "" {
		t.Error("no colors at depth off")
	}
}

func TestParseErrors(t *testing.T) {
	for spec, want := range map[string]string{
		"bold purple": "not a color or an attribute: purple",
		"red blue":    "two colors for one place",
		"bg":          "bg without a color",
		"bg bg red":   "bg twice",
		"color256":    "not a color or an attribute: color256",
		"#12345":      "not a color or an attribute: #12345",
		"bright-gray": "not a color or an attribute: bright-gray",
	} {
		if _, err := Parse(spec); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v; want %q", spec, err, want)
		}
	}
}

// Nearest colors look alike: pure colors land on the cube's corners and
// the 16's bright ones; grays on grays.
func TestNearest(t *testing.T) {
	for _, c := range []struct {
		r, g, b     uint8
		first, last int
		want        int
	}{
		{255, 0, 0, 16, 256, 196}, {0, 0, 0, 16, 256, 16}, {128, 128, 128, 16, 256, 244},
		{255, 0, 0, 0, 16, 9}, {30, 30, 30, 0, 16, 0}, {250, 250, 250, 0, 16, 15},
	} {
		if got := nearest(c.r, c.g, c.b, c.first, c.last); got != c.want {
			t.Errorf("nearest(%d,%d,%d) in %d..%d = %d, want %d", c.r, c.g, c.b, c.first, c.last, got, c.want)
		}
	}
}
