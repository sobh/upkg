package term

import (
	"testing"
	"time"
)

// Each text takes the columns its cursor position answer is past the
// first; answers short of the texts, or none, measure nothing.
func TestMeasure(t *testing.T) {
	tty, answer := newPipeTTY(t)
	answer.WriteString("\x1b[5;2R\x1b[5;2R\x1b[5;3R\x1b[?62c")
	got := measure(tty, []string{"x", "⛩️", "📦"}, time.Second)
	if got["x"] != 1 || got["⛩️"] != 1 || got["📦"] != 2 || len(got) != 3 {
		t.Errorf("widths: %v", got)
	}
	tty, answer = newPipeTTY(t)
	answer.WriteString("\x1b[5;2R\x1b[?62c")
	if got := measure(tty, []string{"x", "📦"}, time.Second); got != nil {
		t.Errorf("an answer short: %v", got)
	}
	tty, _ = newPipeTTY(t)
	start := time.Now()
	if got := measure(tty, []string{"x"}, 50*time.Millisecond); got != nil || time.Since(start) > 500*time.Millisecond {
		t.Errorf("silence: %v after %v", got, time.Since(start))
	}
}
