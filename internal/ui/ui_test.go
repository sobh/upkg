package ui

import (
	"errors"
	"os"
	"testing"

	"github.com/sobh/upkg/internal/config"
)

func terminal(stdout, stderr bool, width int) Terminal {
	return Terminal{
		IsTerminal: func(f *os.File) bool {
			if f == os.Stdout {
				return stdout
			}
			return stderr
		},
		Width: func() int { return width },
	}
}

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		option, setting string
		tty             bool
		want            string
	}{
		{"", "", true, Human}, {"", "", false, Text},
		{"", "json", true, JSON}, {"text", "json", true, Text},
	} {
		s := config.Settings{}
		if c.setting != "" {
			s["UPKG_OUTPUT"] = c.setting
		}
		u, err := Setup(c.option, s, nil, terminal(c.tty, false, 80))
		if err != nil || u.Format != c.want {
			t.Errorf("%+v: %v, %v", c, u, err)
		}
	}
}

func TestProblems(t *testing.T) {
	for _, s := range []config.Settings{
		{"UPKG_OUTPUT": "yaml"}, {"UPKG_TABLE": "round"}, {"UPKG_SEARCH_ORDER": "middle"},
	} {
		_, err := Setup("", s, nil, terminal(true, false, 80))
		var problem *Problem
		if !errors.As(err, &problem) || problem.Code != 1 {
			t.Errorf("%v: err = %v", s, err)
		}
	}
}

func TestStyle(t *testing.T) {
	s := config.Settings{"UPKG_COLORS": "name=1;36:zebra=", "UPKG_LABELS": "installed=INSTALLED"}
	u, err := Setup("", s, []string{"LANG=en_US.UTF-8", "TERM=alacritty", "COLUMNS=90"}, terminal(true, true, 120))
	if err != nil {
		t.Fatal(err)
	}
	st := u.Style
	if !st.Box || !st.Unicode || st.Width != 90 || !st.Links {
		t.Errorf("style = %+v", st)
	}
	if st.Colors["name"] != "1;36" || st.Colors["version"] != "36" {
		t.Errorf("colors: name %q, version %q", st.Colors["name"], st.Colors["version"])
	}
	if st.Labels["installed"] != "INSTALLED" || st.Labels["repository"] != "REPO" {
		t.Errorf("labels = %v", st.Labels)
	}
	if st.Zebra != "" || st.Head != "1;34" {
		t.Errorf("zebra %q, head %q", st.Zebra, st.Head)
	}
	if _, set := st.Colors["zebra"]; set {
		t.Error("zebra is a field's color")
	}
	u, _ = Setup("", config.Settings{"UPKG_COLORS": "header=1;35", "UPKG_TABLE": "plain"}, nil, terminal(true, true, 80))
	if u.Style.Head != "1;35" || u.Style.Zebra != "48;5;236" {
		t.Errorf("header %q, zebra %q", u.Style.Head, u.Style.Zebra)
	}
}

// auto is human on a terminal, else text, as when unset.
func TestAuto(t *testing.T) {
	for onTerminal, want := range map[bool]string{true: Human, false: Text} {
		u, err := Setup("", config.Settings{"UPKG_OUTPUT": Auto}, nil, terminal(onTerminal, false, 80))
		if err != nil || u.Format != want {
			t.Errorf("terminal %v: %v, %v; want %s", onTerminal, u, err, want)
		}
	}
	if u, _ := Setup(Auto, config.Settings{"UPKG_OUTPUT": JSON}, nil, terminal(false, false, 80)); u.Format != Text {
		t.Errorf("-o auto over UPKG_OUTPUT=json: %s", u.Format)
	}
}

func TestNoColorAndConsole(t *testing.T) {
	u, _ := Setup("", config.Settings{"NO_COLOR": "1"}, []string{"TERM=linux"}, terminal(true, true, 80))
	if u.Style.Colors != nil || u.Style.Links {
		t.Errorf("style = %+v", u.Style)
	}
	u, _ = Setup("", config.Settings{}, []string{"TERM=xterm"}, terminal(false, false, 0))
	if u.Style.Colors != nil || u.Style.Links || u.Style.Width != 0 {
		t.Errorf("piped style = %+v", u.Style)
	}
}
