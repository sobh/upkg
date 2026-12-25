package system

import (
	"bytes"
	"errors"
	"testing"
)

func lookFor(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, f := range found {
			if f == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		override string
		found    []string
		want     string
	}{
		{"", []string{"pacman"}, "arch"},
		{"", []string{"apt-get", "dnf"}, "debian"},
		{"", []string{"pkg_add"}, "openbsd"},
		{"void", []string{"pacman"}, "void"},
		{"", nil, ""},
	} {
		if got := Detect(c.override, lookFor(c.found...)); got != c.want {
			t.Errorf("Detect(%q, %v) = %q, want %q", c.override, c.found, got, c.want)
		}
	}
}

func TestQuote(t *testing.T) {
	got := Quote("sudo", "pacman", "-S", "--needed", "git-delta", "", "it's", "a b", "x=1,2")
	want := `sudo pacman -S --needed git-delta '' 'it'\''s' 'a b' x=1,2`
	if got != want {
		t.Errorf("Quote = %s, want %s", got, want)
	}
}

func TestDryRun(t *testing.T) {
	var out bytes.Buffer
	r := &Runner{DryRun: true, Err: &out, IsRoot: func() bool { return false }, LookPath: lookFor("sudo")}
	if err := r.RunRoot("pacman", "-S", "--needed", "bat"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Dry run: sudo pacman -S --needed bat\n" {
		t.Errorf("out = %q", out.String())
	}
}

// Rewrite changes a command once, before doas or sudo.
func TestRewrite(t *testing.T) {
	var out bytes.Buffer
	r := &Runner{DryRun: true, Err: &out, IsRoot: func() bool { return false }, LookPath: lookFor("sudo"),
		Rewrite: func(args []string) []string { return append([]string{args[0], "--yes"}, args[1:]...) }}
	r.RunRoot("pacman", "-S", "bat")
	r.Run("yay", "-S", "foo")
	if want := "Dry run: sudo pacman --yes -S bat\nDry run: yay --yes -S foo\n"; out.String() != want {
		t.Errorf("out = %q, want %q", out.String(), want)
	}
}

func TestRootCommand(t *testing.T) {
	r := &Runner{IsRoot: func() bool { return false }, LookPath: lookFor("doas", "sudo")}
	if root, _ := r.RootCommand(); root != "doas" {
		t.Errorf("root = %q, want doas first", root)
	}
	r.IsRoot = func() bool { return true }
	if root, _ := r.RootCommand(); root != "" {
		t.Errorf("as root: %q", root)
	}
	r = &Runner{IsRoot: func() bool { return false }, LookPath: lookFor()}
	if _, err := r.RootCommand(); err != ErrNoRoot {
		t.Errorf("err = %v", err)
	}
}

func TestRunFailed(t *testing.T) {
	var out bytes.Buffer
	r := &Runner{Out: &out, Err: &out}
	err := r.Run("sh", "-c", "exit 4")
	var failed *Failed
	if !errors.As(err, &failed) || failed.Status != 4 {
		t.Fatalf("err = %v", err)
	}
	if failed.Error() != "Failed with status 4: sh -c 'exit 4'" {
		t.Errorf("message = %q", failed.Error())
	}
}
