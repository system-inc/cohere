package main

import (
	"path"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
)

// TestEveryPlantedFileAnotherRunFormatsIsLaidFormatted: a case is put back after each run that writes, so what such a
// run formats it formats every time, and two kinds of file are read by a run that doesn't format them itself, or that
// did so too late. A tsconfig's options are read before the run rewrites it, so what it keeps is of options that are
// gone. A file of a second project is formatted by that project's own run, beside the first project's, which reads it
// before or after as the machine's load has it: its kept answers are then of one text or the other, and a good case
// tests no cache now and then.
func TestEveryPlantedFileAnotherRunFormatsIsLaidFormatted(test *testing.T) {
	test.Parallel()
	carried_sets.Install()
	cases, readError := readPlantedCases()
	if readError != nil {
		test.Fatal(readError)
	}
	configurations, below := 1, 0
	requireFormatted(test, "the default", "tsconfig.json", plantedConfiguration)
	for _, planted := range cases {
		seconds := planted.secondProjects()
		for _, file := range planted.files {
			_, name, _ := strings.Cut(file.Name, "/")
			switch {
			case isConfiguration(name):
				configurations++
			case isBelowAny(name, seconds):
				below++
			default:
				continue
			}
			requireFormatted(test, planted.name, name, string(file.Data))
		}
	}
	if configurations < 2 || below == 0 {
		test.Fatalf("the cases lay %d tsconfigs and %d files of a second project, so this read none", configurations,
			below)
	}
}

// secondProjects is each folder below the case's own project that holds a tsconfig of its own.
func (planted plantedCase) secondProjects() []string {
	folders := []string{}
	for _, file := range planted.files {
		_, name, _ := strings.Cut(file.Name, "/")
		if folder := path.Dir(name); path.Base(name) == "tsconfig.json" && folder != path.Clean(planted.directory) {
			folders = append(folders, folder)
		}
	}
	return folders
}

// isConfiguration reports whether name is a tsconfig's.
func isConfiguration(name string) bool {
	return strings.HasPrefix(path.Base(name), "tsconfig") && path.Ext(name) == ".json"
}

// isBelowAny reports whether name is in one of folders, at any depth.
func isBelowAny(name string, folders []string) bool {
	for _, folder := range folders {
		if strings.HasPrefix(name, folder+"/") {
			return true
		}
	}
	return false
}

// requireFormatted fails the test when cohere's formatter would write text, the file name of the case called where,
// another way. A file it has no printer for is no run's to format.
func requireFormatted(test *testing.T, where string, name string, text string) {
	test.Helper()
	if !(native.Formatter{}).Handles(name) {
		return
	}
	formatted, formatError := native.FormatStandard("/project/"+name, []byte(text))
	if formatError != nil {
		test.Errorf("%s, %s: %v", where, name, formatError)
		return
	}
	if string(formatted) != text {
		test.Errorf("%s, %s: a run that writes formats it each time the case is put back: lay it as\n%s", where, name,
			formatted)
	}
}
