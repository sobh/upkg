package color

import (
	"strings"
	"testing"
)

func TestSGR(t *testing.T) {
	for _, c := range []struct {
		spec                     Spec
		truecolor, palette, base string
	}{
		{Spec{Foreground: "magenta", Bold: true}, "1;35", "1;35", "1;35"},
		{Spec{Foreground: "bright-blue"}, "94", "94", "94"},
		{Spec{Dim: true}, "2", "2", "2"},
		{Spec{Background: "red", Underline: true}, "4;41", "4;41", "4;41"},
		{Spec{Foreground: "#c678dd"}, "38;2;198;120;221", "38;5;176", "35"},
		{Spec{Foreground: "#fff", Background: "#000", Bold: true}, "1;38;2;255;255;255;48;2;0;0;0", "1;38;5;231;48;5;16", "1;97;40"},
		{Spec{Background: "color236"}, "48;5;236", "48;5;236", "100"},
		{Spec{Foreground: "color208"}, "38;5;208", "38;5;208", "91"},
		{Spec{Foreground: "color3"}, "33", "33", "33"},
		{Spec{}, "", "", ""},
	} {
		s, err := c.spec.Resolve(Names{})
		if err != nil {
			t.Errorf("%+v: %v", c.spec, err)
			continue
		}
		for depth, want := range map[Depth]string{TrueColor: c.truecolor, Palette: c.palette, Basic: c.base} {
			if got := s.SGR(depth); got != want {
				t.Errorf("%+v at %s: %q, want %q", c.spec, depth, got, want)
			}
		}
	}
	if s, _ := (Spec{Foreground: "red", Bold: true}).Resolve(Names{}); s.SGR(None) != "" {
		t.Error("no colors at depth off")
	}
}

// A table decodes into a style, its keys checked; a name a color cannot
// be is an error naming its key.
func TestDecode(t *testing.T) {
	s, err := Decode(map[string]any{"fg": "accent", "bg": "#000", "bold": true, "underline": false})
	if err != nil || s != (Spec{Foreground: "accent", Background: "#000", Bold: true}) {
		t.Errorf("%+v, %v", s, err)
	}
	for _, c := range []struct {
		table map[string]any
		want  string
	}{
		{map[string]any{"fg": 3}, "fg: not a color"},
		{map[string]any{"fg": "bold red"}, "fg: not a color"},
		{map[string]any{"bold": "yes"}, "bold: not true or false"},
		{map[string]any{"color": "red"}, "unknown key: color"},
	} {
		if _, err := Decode(c.table); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v; want %q", c.table, err, c.want)
		}
	}
	for name, spec := range map[string]Spec{
		"purple": {Foreground: "purple"}, "color256": {Foreground: "color256"},
		"#12345": {Background: "#12345"}, "bright-gray": {Foreground: "bright-gray"},
	} {
		if _, err := spec.Resolve(Names{}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !IsSpec(map[string]any{"fg": "red"}) || !IsSpec(map[string]any{}) || IsSpec(map[string]any{"drift": map[string]any{}}) {
		t.Error("IsSpec")
	}
	if back, err := DecodeText(s.Encode()); err != nil || back != s {
		t.Errorf("Encode and back: %+v, %v", back, err)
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

// A theme's names: a role's style, which a style's own attributes add to,
// its foreground as the background in bg; and the palette's colors.
func TestNames(t *testing.T) {
	frost, _ := ParseColor("#88c0d0")
	warn, _ := (Spec{Foreground: "yellow", Bold: true}).Resolve(Names{})
	names := Names{Colors: map[string]Color{"frost": frost}, Styles: map[string]Style{"warn": warn}}
	for _, c := range []struct {
		spec Spec
		want string
	}{
		{Spec{Foreground: "frost"}, "38;2;136;192;208"},
		{Spec{Foreground: "warn", Underline: true}, "1;4;33"},
		{Spec{Background: "frost"}, "48;2;136;192;208"},
		{Spec{Foreground: "warn", Background: "frost"}, "1;33;48;2;136;192;208"},
		{Spec{Background: "warn", Italic: true}, "1;3;43"},
	} {
		s, err := c.spec.Resolve(names)
		if err != nil || s.SGR(TrueColor) != c.want {
			t.Errorf("%+v: %q, %v; want %q", c.spec, s.SGR(TrueColor), err, c.want)
		}
	}
}

// A ramp keeps its ends as they are and mixes between them in OKLab, as
// the depth shows it; a style without a color has none.
func TestRamp(t *testing.T) {
	low, _ := (Spec{Foreground: "#000000"}).Resolve(Names{})
	high, _ := (Spec{Foreground: "#ffffff", Bold: true}).Resolve(Names{})
	got := Ramp(low, high, 3, TrueColor)
	if len(got) != 3 || got[0] != "38;2;0;0;0" || got[2] != "1;38;2;255;255;255" || got[1] != "38;2;99;99;99" {
		t.Errorf("truecolor: %q", got)
	}
	if got := Ramp(low, high, 3, Palette); got[1] != "38;5;241" {
		t.Errorf("256: %q", got)
	}
	bold, _ := (Spec{Bold: true}).Resolve(Names{})
	if Ramp(bold, high, 3, TrueColor) != nil || Ramp(low, high, 3, None) != nil {
		t.Error("a ramp without colors")
	}
	if r, g, b := srgb(oklab(10, 200, 30)); r != 10 || g != 200 || b != 30 {
		t.Errorf("OKLab and back: %d %d %d", r, g, b)
	}
}
