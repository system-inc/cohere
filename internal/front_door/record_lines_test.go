package front_door

import (
	"bufio"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// forEachLine hands each the lines bufio.ScanLines would, on every ending a child writes: a final line with no line
// ending, a blank line, a `\r\n` ending, and nothing at all. A line past the scanner's largest buffer is handed whole.
func TestForEachLineReadsTheLinesAScannerWould(test *testing.T) {
	test.Parallel()
	long := strings.Repeat("x", bufio.MaxScanTokenSize*3)
	inputs := []string{"", "one", "one\n", "one\ntwo", "one\n\ntwo\n", "one\r\ntwo\r\n", "\n", long + "\nend"}
	for _, input := range inputs {
		want := []string{}
		scanner := bufio.NewScanner(strings.NewReader(input))
		scanner.Buffer(make([]byte, 0, 64*1024), len(input)+1)
		for scanner.Scan() {
			want = append(want, scanner.Text())
		}
		got := []string{}
		eachError, readError := forEachLine(strings.NewReader(input), func(line []byte) error {
			got = append(got, string(line))
			return nil
		})
		if eachError != nil || readError != nil || !slices.Equal(got, want) {
			test.Errorf("%.20q: got %d lines (%v, %v), want %d", input, len(got), eachError, readError, len(want))
		}
	}
}

// The first error each returns stops the read and comes back as each's, and a reader that fails comes back as the
// read's, so a caller tells a refused record from unreadable output.
func TestForEachLineStopsAtEachsErrorAndSaysAFailedRead(test *testing.T) {
	test.Parallel()
	refused := errors.New("refused")
	lines := 0
	eachError, readError := forEachLine(strings.NewReader("one\ntwo\nthree\n"), func(line []byte) error {
		lines++
		if string(line) == "two" {
			return refused
		}
		return nil
	})
	if !errors.Is(eachError, refused) || readError != nil || lines != 2 {
		test.Errorf("each's error: %v, read's: %v, after %d lines; want refused, none, 2", eachError, readError, lines)
	}
	broken := errors.New("broken pipe")
	eachError, readError = forEachLine(iotest.ErrReader(broken), func([]byte) error { return nil })
	if eachError != nil || !errors.Is(readError, broken) {
		test.Errorf("each's error: %v, read's: %v; want none, broken pipe", eachError, readError)
	}
}
