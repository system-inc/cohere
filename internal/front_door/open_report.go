package front_door

import (
	"bufio"
	"fmt"
	"path/filepath"

	"github.com/system-inc/cohere/internal/command_line/sentence"
)

// openReport keeps only findings that actually reached the report, after fixes. Children return
// this small record to the discovering parent, which opens the combined set in report order.
type openReport struct {
	Paths   []string
	Checked bool
	// A compiler finding can be global, with no file to open. It still prevents a clean report.
	HasFindings bool
	seen        map[string]bool
}

// add notes a file with a finding, a relative path resolved against workingDirectory, the run's.
func (report *openReport) add(workingDirectory string, path string) {
	if report == nil {
		return
	}
	report.HasFindings = true
	if path == "" {
		return
	}
	cleanPath := filepath.Clean(absoluteFrom(workingDirectory, path))
	if report.seen == nil {
		report.seen = map[string]bool{}
	}
	if !report.seen[cleanPath] {
		report.seen[cleanPath] = true
		report.Paths = append(report.Paths, cleanPath)
	}
}

func (report *openReport) open(out *bufio.Writer, launch func([]string) error) {
	if len(report.Paths) == 0 {
		if report.Checked && !report.HasFindings {
			fmt.Fprintln(out, "No findings.")
		}
		return
	}
	if launchError := launch(report.Paths); launchError != nil {
		fmt.Fprintf(
			out,
			"cohere: %s\n",
			sentence.Of("could not open editor: "+singleLineDescription(launchError.Error())),
		)
	}
}
