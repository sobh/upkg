package term

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Background returns whether the terminal's background is dark or light,
// as far as the environment tells: COLORFGBG, which rxvt and Konsole set,
// or the Linux console, which is dark; "" when it does not tell, and why.
func Background(env map[string]string) (background, why string) {
	if colors := env["COLORFGBG"]; colors != "" {
		fields := strings.Split(colors, ";")
		if n, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
			if n == 7 || n >= 9 && n <= 15 {
				return "light", "COLORFGBG is " + colors
			}
			return "dark", "COLORFGBG is " + colors
		}
	}
	if env["TERM"] == "linux" {
		return "dark", "the Linux console is"
	}
	return "", ""
}

// QueryTimeout is how long upkg waits for the terminal's answer.
const QueryTimeout = 150 * time.Millisecond

// QueryBackground asks the terminal for its background color, on
// /dev/tty, in raw mode: "" when it does not answer in time.
func QueryBackground() (background, why string) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", ""
	}
	defer tty.Close()
	saved, err := stty(tty, "-g")
	if err != nil {
		return "", ""
	}
	if _, err := stty(tty, "raw", "-echo"); err != nil {
		return "", ""
	}
	defer stty(tty, strings.TrimSpace(saved))
	return query(tty, QueryTimeout)
}

// stty runs stty on the terminal, opened anew: os/exec makes a file it
// hands a command blocking, for good, which would make the query's file
// wait past its deadline.
func stty(_ *os.File, args ...string) (string, error) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return "", err
	}
	defer tty.Close()
	cmd := exec.Command("stty", args...)
	cmd.Stdin = tty
	out, err := cmd.Output()
	return string(out), err
}

// deadliner is a terminal to ask: written to, read from until a deadline.
type deadliner interface {
	io.ReadWriter
	SetReadDeadline(time.Time) error
}

var (
	osc11 = regexp.MustCompile(`\x1b\]11;rgba?:([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})`)
	da1   = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

// query asks for the background color (OSC 11), then for the device's
// attributes (DA1), which every terminal answers: that answer ends the
// wait, so that a terminal that does not know OSC 11 costs no timeout, and
// leaves no late answer behind.
func query(tty deadliner, timeout time.Duration) (background, why string) {
	if err := tty.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return "", ""
	}
	if _, err := io.WriteString(tty, "\x1b]11;?\x1b\\\x1b[c"); err != nil {
		return "", ""
	}
	var answer []byte
	buf := make([]byte, 256)
	for !da1.Match(answer) {
		n, err := tty.Read(buf)
		answer = append(answer, buf[:n]...)
		if err != nil || len(answer) > 4096 {
			break
		}
	}
	return parseBackground(answer)
}

// parseBackground reads an OSC 11 answer, rgb:RRRR/GGGG/BBBB, as dark or
// light by its lightness.
func parseBackground(answer []byte) (background, why string) {
	m := osc11.FindSubmatch(answer)
	if m == nil {
		return "", ""
	}
	var channels [3]float64
	for i := range channels {
		v, _ := strconv.ParseUint(string(m[i+1]), 16, 16)
		channels[i] = float64(v) / float64(uint64(1)<<(4*len(m[i+1]))-1)
	}
	// Relative luminance, of the channels as they are: enough to tell.
	lightness := 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
	rgb := string(bytes.TrimPrefix(m[0], []byte("\x1b]11;")))
	if lightness > 0.5 {
		return "light", "the terminal answers " + rgb
	}
	return "dark", "the terminal answers " + rgb
}
