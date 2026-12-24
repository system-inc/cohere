package documentation_data

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/release/changelog"
)

// ChangelogEntry is one release's section of CHANGELOG.md, or one series'.
type ChangelogEntry struct {
	Version string `json:"version"`
	// Date is the release date the heading gives, empty while the release is unreleased and for a series.
	Date       string `json:"date,omitempty"`
	Unreleased bool   `json:"unreleased,omitempty"`
	// Series marks a section that holds a whole series, `## 0.2`, whose releases, 0.2.N for each pull request
	// that changed a binary, are cut from main with no section of their own (#xf57an5). Version is then the
	// series' major.minor, and Lines say only the Go it is built with: what changed is in changelog.EntryDirectory.
	Series bool `json:"series,omitempty"`
	// Anchor is the id GitHub gives the heading, so a link into the file and into the site agree.
	Anchor string `json:"anchor"`
	// Lines are the section's Markdown, everything under the heading up to the next release, a line each, joined by
	// newlines. The last is empty, for the newline the section ends in.
	Lines []string `json:"lines"`
}

// releaseHeading matches a release's heading as internal/release/changelog renders it: `## 1.0.0 (date)`
// or `## 1.0.0 (unreleased)`.
var releaseHeading = regexp.MustCompile(`^## (\d+\.\d+\.\d+\S*) \(([^)]+)\)$`)

// seriesHeading matches a series' heading, `## 0.2`: every release of that major.minor reads its section.
var seriesHeading = regexp.MustCompile(`^## (\d+\.\d+)$`)

// parseChangelog splits CHANGELOG.md into its releases, newest first, as the file orders them. A second- level heading
// that is not a release refuses the parse, so a reshaped file fails here rather than publishing a release with
// another's notes. So does a series' section that says more than its Go, since an entry written there makes one file
// every change adds to, which grows with each and conflicts between any two (#9en2kz6).
func parseChangelog(contents []byte) ([]ChangelogEntry, error) {
	entries := []ChangelogEntry{}
	var body []string
	misplaced := ""
	flush := func() {
		if len(entries) > 0 {
			section := strings.TrimSpace(strings.Join(body, "\n")) + "\n"
			entries[len(entries)-1].Lines = strings.Split(section, "\n")
			if _, more, found := strings.Cut(section, "\n\n"); found && entries[len(entries)-1].Series {
				misplaced = more
			}

		}
		body = nil
	}
	for _, line := range strings.Split(string(contents), "\n") {
		if !strings.HasPrefix(line, "## ") {
			if len(entries) > 0 {
				body = append(body, line)
			}
			continue
		}
		if series := seriesHeading.FindStringSubmatch(line); series != nil {
			flush()
			entries = append(entries, ChangelogEntry{
				Version: series[1],
				Anchor:  headingAnchor(strings.TrimPrefix(line, "## ")),
				Series:  true,
			})
			continue
		}
		match := releaseHeading.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf(
				"documentation_data: CHANGELOG.md heading %q is not a release (## <version> (<date>|unreleased)) "+
					"or a series (## <major>.<minor>)",
				line,
			)
		}
		flush()
		entry := ChangelogEntry{Version: match[1], Anchor: headingAnchor(strings.TrimPrefix(line, "## "))}
		if match[2] == "unreleased" {
			entry.Unreleased = true
		} else {
			entry.Date = match[2]
		}
		entries = append(entries, entry)
	}
	flush()
	if len(entries) == 0 {
		return nil, fmt.Errorf("documentation_data: CHANGELOG.md has no release")
	}
	if misplaced != "" {
		return nil, fmt.Errorf(
			"documentation_data: CHANGELOG.md says of a series only the Go it's built with. What changed goes in a "+
				"file of its own, so move this out of CHANGELOG.md into %s:\n\n%s",
			changelog.EntryPath(time.Now(), misplaced),
			misplaced,
		)
	}
	return entries, nil
}

// headingAnchor is the id GitHub gives a heading: lowercased, punctuation other than hyphens dropped,
// spaces as hyphens. `1.0.0 (unreleased)` is `100-unreleased`.
func headingAnchor(heading string) string {
	var anchor strings.Builder
	for _, character := range strings.ToLower(heading) {
		switch {
		case character == ' ':
			anchor.WriteRune('-')
		case character == '-' || character == '_',
			character >= 'a' && character <= 'z',
			character >= '0' && character <= '9':
			anchor.WriteRune(character)
		}
	}
	return anchor.String()
}
