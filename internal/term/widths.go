package term

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MeasureWidths asks the terminal how many columns each text takes, on
// /dev/tty, in raw mode: what it moves the cursor, which is what lines a
// table up, whatever widths Unicode and upkg give them. nil when it does
// not answer in time.
func MeasureWidths(texts []string) map[string]int {
	if len(texts) == 0 {
		return nil
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	defer tty.Close()
	saved, err := stty(tty, "-g")
	if err != nil {
		return nil
	}
	if _, err := stty(tty, "raw", "-echo"); err != nil {
		return nil
	}
	defer stty(tty, strings.TrimSpace(saved))
	return measure(tty, texts, QueryTimeout)
}

var cursorPosition = regexp.MustCompile(`\x1b\[[0-9]+;([0-9]+)R`)

// measure prints each text at the start of the line, then asks where the
// cursor is (CSI 6n); erases the line; and asks for the device's
// attributes (DA1), whose answer ends the wait, as query's does. A text
// takes the columns its answer's column is past the first.
func measure(tty deadliner, texts []string, timeout time.Duration) map[string]int {
	if err := tty.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil
	}
	var request strings.Builder
	for _, text := range texts {
		request.WriteString("\r" + text + "\x1b[6n")
	}
	request.WriteString("\r\x1b[K\x1b[c")
	if _, err := io.WriteString(tty, request.String()); err != nil {
		return nil
	}
	var answer []byte
	buf := make([]byte, 1024)
	for !da1.Match(answer) {
		n, err := tty.Read(buf)
		answer = append(answer, buf[:n]...)
		if err != nil || len(answer) > 64<<10 {
			break
		}
	}
	columns := cursorPosition.FindAllSubmatch(answer, -1)
	if len(columns) != len(texts) {
		return nil
	}
	widths := make(map[string]int, len(texts))
	for i, text := range texts {
		column, _ := strconv.Atoi(string(columns[i][1]))
		widths[text] = column - 1
	}
	return widths
}
