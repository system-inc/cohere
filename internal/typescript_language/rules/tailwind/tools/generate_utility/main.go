// Command generate_utility captures what the shipped Tailwind does with a repository's own `@utility` blocks, so that
// the Go evaluator in internal/typescript_language/rules/tailwind/collapse/utility.go is tested against measurements
// rather than against a reading of `createCssUtility`.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_utility -theme <theme.css> \
//	    [-resolve-root <directory>] [-output <directory>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// enumerate.mjs prints is cut by recorded.Split into part_<n>.json files in the -output directory, which
// the tests read back through recorded.Join. `-resolve-root` is where `@import "tailwindcss"` resolves
// from, for a theme with no install of its own, as the public theme has none.
//
// The population is chosen so that a clean result is evidence rather than a coincidence, which for
// this component is not a rhetorical concern: the mechanism it ports was predicted by the
// architecture analysis and then confirmed at scale by Phase 0, so the answer was known before the
// Go was written and a suite that only confirmed it would have proved nothing about the Go.
//
// Two halves, and both are load-bearing:
//
//   - The repository half, which is the registry classes on `@utility` roots plus a shape sweep. It
//     covers the 18 known exceptions exactly as generate_descriptors reported them, and the
//     exception set is read out of that tool's own report rather than re-derived here. A first
//     attempt did re-derive it with a proxy and got 30 instead of 18, because `<root>-full` also
//     resolves through two paths and the descriptor model answers it correctly.
//
//   - The synthetic half, small standalone design systems reaching branches the repository's blocks
//     never do: `--value(percentage)` and its integer guard, `--modifier(…)` and the post-conditions
//     that gate it, `--default(…)`, and quoted literals. Each was found by mutating the Go and
//     watching nothing fail. Without them, four ported branches have coverage in the diff and
//     nothing behind it.
//
// Running the repository half invokes generate_descriptors, which takes several minutes. That is
// the right place to pay for the exception set being defined by the tool that measured it.
//
// # What is recorded, and what is generated (#1mcvp3r)
//
// Node runs twice. `--inputs-only` prints the `@utility` blocks and the theme's namespaces, from which
// collapse.UtilitySweepClasses builds the shape sweep, and the second run measures that sweep beside the
// registry classes. The sweep is about five thousand classes and as many answers, most of them a
// rejection, so it is recorded by place: the population's size and digest, which utility_test.go holds
// the sweep it builds from the same blocks and namespaces to, and for each class in order an index into a
// table of Tailwind's distinct parses and one into its distinct readings. The registry classes the sweep
// does not hold are recorded whole.
//
// Every synthetic system imports the framework's default theme, about four hundred entries, and records
// only the entries it adds or changes; the default's size and digest are recorded once, and the test
// reads the default from the vendored tailwindcss and holds it to them.
//
// `-check` regenerates and fails when any committed part differs from what the document splits into now, or a part is
// left past them, which is what makes a Tailwind upgrade that changes utility evaluation show up as a failing gate
// instead of a silent behavior change. Like the other internal/typescript_language/rules/tailwind/tools/generate_*
// tools, nothing invokes it automatically.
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
	"strings"

	"github.com/system-inc/cohere/internal/testing/recorded"
	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

func main() {
	theme := flag.String(
		"theme",
		"",
		"path to the repository's theme entry point (the CSS file that imports tailwindcss)",
	)
	resolveRoot := flag.String(
		"resolve-root",
		"",
		"where bare specifiers such as tailwindcss resolve from, when not beside the theme",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "utility_fixtures_public"),
		"the directory to write the fixture's parts into",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *theme == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-theme is required")
		os.Exit(2)
	}

	generated, enumerateError := generate(*theme, *resolveRoot)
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
			fmt.Fprintf(os.Stderr, "%v; rerun without -check\n", checkError)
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
		TailwindVersion     string            `json:"tailwindVersion"`
		UtilityBlocks       []json.RawMessage `json:"utilityBlocks"`
		PerDeclarationRoots []string          `json:"perDeclarationRoots"`
		KnownExceptions     []json.RawMessage `json:"knownExceptions"`
		ShadowQuirkProbes   []json.RawMessage `json:"shadowQuirkProbes"`
		SyntheticCases      []json.RawMessage `json:"syntheticCases"`
		Sweep               struct {
			Count int `json:"count"`
		} `json:"sweep"`
		Cases        []json.RawMessage `json:"cases"`
		NullReadings int               `json:"nullReadings"`
	}
	if decodeError := json.Unmarshal(generated, &summary); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "summarize: %v\n", decodeError)
		os.Exit(1)
	}

	// The counts are printed rather than only the filename. The number that matters is the
	// exception count: it is this component's acceptance criterion, and a run that produced a
	// different one is a change in what the port has to answer rather than a fixture refresh.
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"wrote %s in %d parts: tailwind %s, %d @utility blocks, %d roots resolving per declaration, "+
			"%d registry classes the descriptor model declines, %d shadow-quirk probes recorded and not modelled, "+
			"%d synthetic design systems, %d measured classes (%d swept, %d more from the registry) of which %d "+
			"Tailwind rejects\n",
		*output,
		len(parts),
		summary.TailwindVersion,
		len(summary.UtilityBlocks),
		len(summary.PerDeclarationRoots),
		len(summary.KnownExceptions),
		len(summary.ShadowQuirkProbes),
		len(summary.SyntheticCases),
		summary.Sweep.Count+len(summary.Cases),
		summary.Sweep.Count,
		len(summary.Cases),
		summary.NullReadings,
	)
}

// generate asks Node for the inputs, builds the sweep, has Node measure it, and writes the record.
func generate(theme string, resolveRoot string) ([]byte, error) {
	inputsDocument, inputsError := runNode(theme, resolveRoot, "--inputs-only")
	if inputsError != nil {
		return nil, inputsError
	}
	var inputs struct {
		KeysByNamespace map[string][]string `json:"keysByNamespace"`
		UtilityBlocks   []struct {
			Name string `json:"name"`
		} `json:"utilityBlocks"`
	}
	if decodeError := json.Unmarshal(inputsDocument, &inputs); decodeError != nil {
		return nil, fmt.Errorf("decoding the inputs: %w", decodeError)
	}
	var roots []string
	for _, block := range inputs.UtilityBlocks {
		if root, isFunctional := strings.CutSuffix(block.Name, "-*"); isFunctional {
			roots = append(roots, root)
		}
	}
	sweep, sweepError := tailwind.UtilitySweepClasses(roots, inputs.KeysByNamespace)
	if sweepError != nil {
		return nil, sweepError
	}

	scratch, scratchError := os.MkdirTemp("", "generate-utility-")
	if scratchError != nil {
		return nil, scratchError
	}
	populationPath := filepath.Join(scratch, "sweep.json")
	defer func() {
		// Ignored: a temporary file left behind is the system's to clear, and the record is unaffected.
		_ = os.Remove(populationPath)
		// Ignored: as above, and a directory still holding a file it could not remove stays with it.
		_ = os.Remove(scratch)
	}()
	classNames := make([]string, 0, len(sweep))
	for _, class := range sweep {
		classNames = append(classNames, class.ClassName)
	}
	population, encodeError := json.Marshal(classNames)
	if encodeError != nil {
		return nil, encodeError
	}
	if writeError := os.WriteFile(populationPath, population, 0o644); writeError != nil {
		return nil, writeError
	}
	measured, measureError := runNode(theme, resolveRoot, "--population", populationPath)
	if measureError != nil {
		return nil, measureError
	}
	return record(measured, sweep)
}

// runNode runs enumerate.mjs and returns what it prints.
//
// Tailwind is JavaScript and there is no faithful way to ask it these questions from Go. The
// boundary is here, at generation time, and never at lint time: the committed fixture is what the
// test reads.
func runNode(theme string, resolveRoot string, extra ...string) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	arguments := []string{script, theme}
	if resolveRoot != "" {
		arguments = append(arguments, "--resolve-root", resolveRoot)
	}
	arguments = append(arguments, extra...)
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
