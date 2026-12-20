// Command format_standard rewrites each file it is given in the standard format, through native.FormatStandard, the one
// helper every generator in cohere writes through.
//
// Usage:
//
//	go run ./internal/format/native/tools/format_standard <file>...
//
// For a generator that cannot call the helper itself because it is not Go, such as
// internal/typescript_language/tools/option_schemas/extract.mjs, which runs this on what it wrote. A Go generator calls
// native.FormatStandard on its bytes before writing them, and never runs this (#4wjhppw).
package main

import (
	"fmt"
	"os"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
)

func main() {
	// The settings reader reads the sets cohere carries only once they are installed, so this is first.
	carried_sets.Install()
	if len(os.Args) < 2 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "format_standard: name the files to format")
		os.Exit(2)
	}
	for _, fileName := range os.Args[1:] {
		if formatFileError := formatFile(fileName); formatFileError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "format_standard: %v\n", formatFileError)
			os.Exit(1)
		}
	}
}

// formatFile rewrites one file in the standard format, leaving it untouched when it already is.
func formatFile(fileName string) error {
	text, readError := os.ReadFile(fileName)
	if readError != nil {
		return readError
	}
	formatted, formatStandardError := native.FormatStandard(fileName, text)
	if formatStandardError != nil {
		return formatStandardError
	}
	if string(formatted) == string(text) {
		return nil
	}
	information, statError := os.Stat(fileName)
	if statError != nil {
		return statError
	}
	return os.WriteFile(fileName, formatted, information.Mode().Perm())
}
