package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"unicode"
)

// Clean replaces control characters, keeping newlines, so untrusted message
// content never becomes terminal control sequences.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}

// OneLine is Clean with newlines replaced by spaces.
func OneLine(s string) string { return strings.ReplaceAll(Clean(s), "\n", " ") }

// Command runs stty on the terminal in and returns its output.
func Command(in *os.File, args ...string) ([]byte, error) {
	c := exec.Command("stty", args...)
	c.Stdin = in
	return c.Output()
}

// Is reports whether v is a terminal and returns it as a file.
func Is(v any) (*os.File, bool) {
	f, ok := v.(*os.File)
	if !ok {
		return nil, false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil, false
	}
	_, err = Command(f, "-g")
	return f, err == nil
}

// Interactive returns the input terminal when both streams are
// terminals, that is, when a person is watching and can type.
func Interactive(input io.Reader, output io.Writer) (*os.File, bool) {
	in, inputOK := Is(input)
	_, outputOK := Is(output)
	return in, inputOK && outputOK
}

// Size returns the width and height of the terminal, 80x24 when unknown.
func Size(in *os.File) (int, int) {
	out, err := Command(in, "size")
	if err != nil {
		return 80, 24
	}
	var rows, cols int
	if _, err = fmt.Sscan(string(out), &rows, &cols); err != nil || rows < 4 || cols < 10 {
		return 80, 24
	}
	return cols, rows
}
