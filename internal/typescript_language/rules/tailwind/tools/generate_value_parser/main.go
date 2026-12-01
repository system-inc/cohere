// Command generate_value_parser captures the node tree the real Tailwind value parser produces
// for a corpus of CSS value shapes, so that the Go port in internal/tailwind is tested against
// measurements rather than against a reading of the TypeScript source.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_value_parser \
//	    -package-root <tailwindcss package> [-output <directory>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// the Node side prints is cut by recorded.Split into part_<n>.json files in the -output directory,
// collapse/testdata/valueparser_fixtures by default, which the tests read back through recorded.Join.
//
// The distinction this tool exists to enforce is the same one generate_data_type enforces:
// reading the source and asking Tailwind are different claims. For this parser they disagree in
// places a careful reader would not predict, because several behaviors fall out of JavaScript
// semantics rather than intent. `a)b` parses to a single word `b`, the pending `a` discarded by an
// optional chain against an empty stack. A trailing `\` produces the literal word `\undefined`.
// `foo(bar` puts `bar` at the top level rather than inside the function it visually sits in. A
// transcription would plausibly get all three wrong, and each wrong answer is well-formed enough to
// survive review.
//
// `-check` regenerates and fails when any committed part differs from what the document splits into
// now, or a part is left past them, which is what makes a
// Tailwind upgrade that changes a tree show up as a failing gate instead of a silent behavior
// change. Like generate_data_type and generate_collapse, nothing invokes it automatically;
// it is a manual gate.
//
// Node is required to run it and never to use the result.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

func main() {
	packageRoot := flag.String(
		"package-root",
		"",
		"path to the tailwindcss package root (the directory holding package.json)",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "valueparser_fixtures"),
		"the directory to write the fixture's parts into",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *packageRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-package-root is required")
		os.Exit(2)
	}

	generated, enumerateError := enumerate(*packageRoot)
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
		fmt.Fprintf(os.Stderr, "%s matches Tailwind, %d parts\n", *output, len(parts))
		return
	}

	if writeError := recorded.WriteParts(*output, parts); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *output, writeError)
		os.Exit(1)
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(os.Stderr, "wrote %s\n", *output)
}

// enumerate runs the Node side and returns its JSON, verified to be well-formed and non-trivial.
//
// The size check is not decoration. A corpus that silently shrank to a handful of cases is the
// failure mode this whole approach exists to prevent, and it would otherwise look like a passing
// run.
func enumerate(packageRoot string) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	command := exec.Command("node", script, packageRoot)
	command.Stderr = os.Stderr
	out, outputError := command.Output()
	if outputError != nil {
		return nil, fmt.Errorf("node %s: %w", script, outputError)
	}

	var parsed struct {
		TailwindVersion string `json:"tailwindVersion"`
		ParseSymbol     string `json:"parseSymbol"`
		// Cases is only counted here, so each case stays undecoded.
		Cases []json.RawMessage `json:"cases"`
	}
	if decodeError := json.Unmarshal(out, &parsed); decodeError != nil {
		return nil, fmt.Errorf("parse enumeration: %w", decodeError)
	}
	if parsed.TailwindVersion == "" {
		return nil, fmt.Errorf("enumeration reported no Tailwind version")
	}
	if parsed.ParseSymbol == "" {
		return nil, fmt.Errorf("enumeration did not report which bundle symbol it extracted")
	}
	if len(parsed.Cases) < 250 {
		return nil, fmt.Errorf(
			"enumeration produced only %d cases; the corpus is meant to be several hundred shapes",
			len(parsed.Cases),
		)
	}
	return out, nil
}
