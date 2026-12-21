package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A why-line's named read is said with the lines of its test log around it (#ed15d0h): the read's own line marked, the
// readContextLines before it and after it, each named read once, a path the log never reads left out, and past
// readContextMost reads the rest counted rather than said.
func TestANamedReadIsSaidWithItsTestLogAroundIt(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	log := []string{}
	for index := range 20 {
		log = append(log, fmt.Sprintf("stat %s", filepath.Join(tree, "walked", fmt.Sprint(index))))
	}
	read := "internal/rules/nexus/rule.go"
	log[10] = "open " + filepath.Join(tree, filepath.FromSlash(read))
	said := readContext(log, []string{"never/read.go", read}, tree, tree)
	want := []string{"its test log reads " + read + " at line 11 of 20:"}
	for index := 2; index <= 18; index++ {
		mark := " "
		if index == 10 {
			mark = ">"
		}
		want = append(want, "  "+mark+" "+log[index])
	}
	if !slices.Equal(said, want) {
		test.Errorf("the read is said as\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}

	// Five named reads at the log's two ends and its middle: three said, each with what lies within the log, and
	// two counted.
	changed := []string{}
	for _, index := range []int{0, 5, 19, 12, 15} {
		path := fmt.Sprintf("walked/%d", index)
		changed = append(changed, path)
	}
	said = readContext(log, changed, tree, tree)
	headings := slices.DeleteFunc(slices.Clone(said), func(line string) bool {
		return !strings.HasPrefix(line, "its test log reads ")
	})
	if !slices.Equal(headings, []string{"its test log reads walked/0 at line 1 of 20:",
		"its test log reads walked/5 at line 6 of 20:", "its test log reads walked/19 at line 20 of 20:"}) {
		test.Errorf("the reads said are %q, want the first three named", headings)
	}
	if last := said[len(said)-1]; last != "and 2 more reads, not shown" {
		test.Errorf("the reads past the most end on %q, want them counted", last)
	}
	if len(said) != 3+9+14+9+1 {
		test.Errorf("the three reads are said in %d lines, want 36, each read's lines held to the log's ends:\n%s",
			len(said), strings.Join(said, "\n"))
	}
}

// A read the log names by a relative path is found as the why-line found it, from the tested package's directory and
// each chdir after it, and every log in a joined test log starts from that directory again at its header line.
func TestANamedReadIsFoundFromItsPackageAndEachChdir(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	directory := filepath.Join(tree, "internal", "driver")
	log := []string{"# test log", "open data.txt", "chdir ..", "open driver/more", "# test log", "stat main.go"}
	said := readContext(log, []string{"internal/driver/more", "internal/driver/main.go", "internal/driver/data.txt"},
		directory, tree)
	headings := slices.DeleteFunc(slices.Clone(said), func(line string) bool {
		return !strings.HasPrefix(line, "its test log reads ")
	})
	if want := []string{"its test log reads internal/driver/more at line 4 of 6:",
		"its test log reads internal/driver/main.go at line 6 of 6:",
		"its test log reads internal/driver/data.txt at line 2 of 6:"}; !slices.Equal(headings, want) {
		test.Errorf("the reads are found as %q, want %q", headings, want)
	}
}
