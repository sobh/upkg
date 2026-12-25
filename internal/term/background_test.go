package term

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBackgroundFromEnvironment(t *testing.T) {
	for env, want := range map[string]string{
		"COLORFGBG=15;0": "dark", "COLORFGBG=0;15": "light", "COLORFGBG=0;default;7": "light",
		"TERM=linux": "dark", "TERM=foot": "",
	} {
		key, value, _ := strings.Cut(env, "=")
		if got, _ := Background(map[string]string{key: value}); got != want {
			t.Errorf("%s: %q, want %q", env, got, want)
		}
	}
}

func TestParseBackground(t *testing.T) {
	for answer, want := range map[string]string{
		"\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[?62;22c": "dark",
		"\x1b]11;rgb:ffff/ffff/ffff\x07\x1b[?1;2c":     "light",
		"\x1b]11;rgb:fd/f6/e3\x07":                     "light", // Solarized light
		"\x1b]11;rgb:2e2e/3434/4040\x1b\\":             "dark",  // Nord
		"\x1b[?1;2c":                                   "",      // no OSC 11
		"garbage":                                      "",
	} {
		if got, _ := parseBackground([]byte(answer)); got != want {
			t.Errorf("%q: %q, want %q", answer, got, want)
		}
	}
}

// pipeTTY is a terminal of pipes: what upkg writes goes to out, and it
// reads what the test writes to answer.
type pipeTTY struct {
	in  *os.File // upkg reads
	out *os.File // upkg writes
}

func (p pipeTTY) Read(b []byte) (int, error)        { return p.in.Read(b) }
func (p pipeTTY) Write(b []byte) (int, error)       { return p.out.Write(b) }
func (p pipeTTY) SetReadDeadline(t time.Time) error { return p.in.SetReadDeadline(t) }

func newPipeTTY(t *testing.T) (pipeTTY, *os.File) {
	t.Helper()
	inR, inW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	go func() { buf := make([]byte, 64); outR.Read(buf) }()
	t.Cleanup(func() { inR.Close(); inW.Close(); outR.Close(); outW.Close() })
	return pipeTTY{inR, outW}, inW
}

// An answer ends the wait; DA1 alone says there is none, at once; silence
// waits out the timeout.
func TestQuery(t *testing.T) {
	tty, answer := newPipeTTY(t)
	answer.WriteString("\x1b]11;rgb:ffff/ffff/ffff\x1b\\\x1b[?62c")
	if got, _ := query(tty, time.Second); got != "light" {
		t.Errorf("an answer: %q", got)
	}
	tty, answer = newPipeTTY(t)
	answer.WriteString("\x1b[?62c")
	start := time.Now()
	if got, _ := query(tty, time.Second); got != "" || time.Since(start) > 500*time.Millisecond {
		t.Errorf("DA1 alone: %q after %v", got, time.Since(start))
	}
	tty, _ = newPipeTTY(t)
	start = time.Now()
	if got, _ := query(tty, 50*time.Millisecond); got != "" || time.Since(start) > 500*time.Millisecond {
		t.Errorf("silence: %q after %v", got, time.Since(start))
	}
}
