// Command generate_css_parser captures parse trees from the real Tailwind CSS parser, so that the Go port in
// internal/typescript_language/rules/tailwind/collapse/css_parser.go is tested against measurements rather than against
// a reading of the TypeScript source.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_css_parser \
//	    -package-root <tailwindcss package> [-stylesheets <corpus.json>] [-output <directory>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// the Node side prints is cut by recorded.Split into part_<n>.json files in the -output directory,
// collapse/testdata/cssparser_fixtures by default, which the tests read back through recorded.Join.
//
// Run it from the repository root, where both path defaults resolve.
//
// The distinction this tool enforces is the one generate_data_type and generate_syntax_tree enforce,
// and for this component it lands on the custom-property branch. A `--foo` declaration keeps the
// literal newlines and indentation of its source, because that branch slices the input directly
// rather than routing bytes through the whitespace-collapsing buffer every other declaration uses.
// A port that treats custom properties as ordinary declarations returns the same values with
// interior whitespace collapsed to single spaces: plausible on inspection, wrong on every real
// theme entry, and invisible without a measured fixture.
//
// `-stylesheets` names a JSON array of `{name, path}`, each path relative to the array's own file,
// so the corpus also carries whole stylesheets: a made-up product's entry file, its @import graph,
// a long @theme block and its @utility and @keyframes files, all written in cohere under
// collapse/testdata/cssparser_corpus, which is the default. Constructed one-branch inputs miss what
// those files reach, such as an empty block closing at the top level. Passing an empty value
// captures only the synthetic branch-coverage cases.
//
// `-check` regenerates and fails when any committed part differs from what the document splits into now, or a part is
// left past them, which is what makes a Tailwind upgrade that changes parsing show up as a failing gate instead of a
// silent behavior change. Like the other internal/typescript_language/rules/tailwind/tools/generate_* tools, nothing
// invokes it automatically; it is a manual gate.
//
// Node is required to run it and never to use the result.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

// collapseTestdata is where the parser test reads its fixture and corpus, relative to the
// repository root.
var collapseTestdata = filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata")

func main() {
	packageRoot := flag.String(
		"package-root",
		"",
		"path to the tailwindcss package root (the directory holding package.json)",
	)
	stylesheets := flag.String(
		"stylesheets",
		filepath.Join(collapseTestdata, "cssparser_corpus", "stylesheets.json"),
		"path to a JSON array of {name, path} naming whole stylesheets to include; empty for none",
	)
	output := flag.String(
		"output",
		filepath.Join(collapseTestdata, "cssparser_fixtures"),
		"the directory to write the fixture's parts into",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *packageRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-package-root is required")
		os.Exit(2)
	}

	generated, enumerateError := enumerate(*packageRoot, *stylesheets)
	if enumerateError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "enumerate: %v\n", enumerateError)
		os.Exit(1)
	}

	parts, splitError := recorded.Split(generated, recorded.PartLimit)
	if splitError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "split: %v\n", splitError)
		os.Exit(1)
	}

	if *check {
		if checkError := recorded.CheckParts(*output, parts); checkError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "%v; rerun without -check and read the diff\n", checkError)
			os.Exit(1)
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(os.Stderr, "%s is up to date, %d parts\n", *output, len(parts))
		return
	}

	if writeError := recorded.WriteParts(*output, parts); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *output, writeError)
		os.Exit(1)
	}

	var summary struct {
		TailwindVersion    string            `json:"tailwindVersion"`
		ParseExportName    string            `json:"parseExportName"`
		StylesheetCount    int               `json:"stylesheetCount"`
		ThemeEntryCount    int               `json:"themeEntryCount"`
		UtilityBlockCount  int               `json:"utilityBlockCount"`
		CustomVariantCount int               `json:"customVariantCount"`
		Cases              []json.RawMessage `json:"cases"`
		ErrorCases         []json.RawMessage `json:"errorCases"`
	}
	if decodeError := json.Unmarshal(generated, &summary); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "summarize: %v\n", decodeError)
		os.Exit(1)
	}

	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"wrote %s: tailwind %s, parse() located by identity as %s, %d parse cases and %d error cases; "+
			"across %d whole stylesheets Tailwind saw %d @theme entries, %d @utility blocks, %d @custom-variant rules\n",
		*output,
		summary.TailwindVersion,
		summary.ParseExportName,
		len(summary.Cases),
		len(summary.ErrorCases),
		summary.StylesheetCount,
		summary.ThemeEntryCount,
		summary.UtilityBlockCount,
		summary.CustomVariantCount,
	)
}

// enumerate runs the Node side and returns its JSON.
//
// Tailwind is JavaScript and there is no faithful way to ask it these questions from Go. The
// boundary is here, at generation time, and never at lint time: the committed fixture is what the
// test reads.
func enumerate(packageRoot, stylesheets string) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	arguments := []string{script, packageRoot}
	if stylesheets != "" {
		arguments = append(arguments, stylesheets)
	}

	command := exec.Command("node", arguments...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	if runError := command.Run(); runError != nil {
		return nil, fmt.Errorf("node %s: %w\n%s", script, runError, stderr.String())
	}
	return stdout.Bytes(), nil
}
