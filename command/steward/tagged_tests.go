package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// taggedJobsLine is the script's line for the tagged jobs (macBoxTaggedLine): a row a line, the directory, the tag, the
// plain job's -run and the -race job's, or `-` for a row with no -race job, which hold no space, for each tagged
// package of the tree at root. A row whose tag selects no test is an error naming it (tagged_tests.Run), never a line
// left out.
func taggedJobsLine(root string) (string, error) {
	rows := []string{}
	for _, row := range tagged_tests.Rows {
		if information, statError := os.Stat(
			filepath.Join(root, filepath.FromSlash(row.Directory)),
		); statError != nil ||
			!information.IsDir() {
			continue
		}
		run, runError := tagged_tests.Run(root, row, false)
		if runError != nil {
			return "", runError
		}
		raceRun := "-"
		if row.Race {
			if raceRun, runError = tagged_tests.Run(root, row, true); runError != nil {
				return "", runError
			}
		}
		rows = append(rows, row.Directory+" "+row.Tag+" "+run+" "+raceRun)
	}
	if len(rows) == 0 {
		return macBoxTaggedLine, nil
	}
	return "taggedJobs=" + shellQuoted(strings.Join(rows, "\n")), nil
}
