package documentation_data

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data/paths"
)

// seriesSection is a series' Markdown, with entries in two parts and one that runs onto a second line.
const seriesSection = `Built with go1.27.5.

### Added

- The first entry added, which runs past one line of the file and so onto a
  second, "quoted" (#aaaaaaa).
- The second entry added (#bbbbbbb).

### Fixed

- The first entry fixed (#ccccccc).
- The second entry fixed (#ddddddd).`

// Every line of a section in CHANGELOG.md is a line of its own in the generated data, in the same order and each
// ending in a comma, the section's last line among them. So an entry added anywhere adds lines to the data and changes
// none, and git merges two changes to the data wherever it merges them in CHANGELOG.md (#46578e4).
func TestEachLineOfAChangelogSectionIsALineOfTheGeneratedData(test *testing.T) {
	test.Parallel()
	entries, parseError := parseChangelog([]byte("# Changelog\n\n## 0.2\n\n" + seriesSection +
		"\n\n## 0.1.1 (2026-11-03)\n\nNo rule set changed.\n"))
	if parseError != nil {
		test.Fatal(parseError)
	}
	data, encodeError := encode(paths.ChangelogPath, entries)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	want := "        \"lines\": [\n"
	for _, line := range strings.Split(seriesSection, "\n") {
		quoted, quoteError := json.Marshal(line)
		if quoteError != nil {
			test.Fatal(quoteError)
		}
		want += "            " + string(quoted) + ",\n"
	}
	want += "            \"\"\n        ]\n"
	if !strings.Contains(string(data), want) {
		test.Errorf("the generated data is\n%s\nwithout the section's lines as\n%s", data, want)
	}
}
