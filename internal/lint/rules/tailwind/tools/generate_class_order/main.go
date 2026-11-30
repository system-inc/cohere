// Command generate_class_order captures the Tier 2 differential fixture: `{order, count}` for every
// class each design system's corpus writes, as the shipped Tailwind computes it, together with the
// per-repository tables the Go side needs to answer the same question. The registry half of the
// differential reads the readings oracle, which tools/generate_readings records (#1mcvp3r).
//
// Usage:
//
//	go run ./internal/lint/rules/tailwind/tools/generate_class_order \
//	    [-systems <systems.json>] [-output <directory>] [-resolve-root <dir>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// this tool assembles from the three scripts is cut by recorded.Split into part_<n>.json files in the
// -output directory, collapse/testdata/classorder_fixtures by default, which the tests read back through
// recorded.Join.
//
// Run from the repository root, where systems.json's paths are relative to. The committed fixture is
// made on the two themes it names, the public theme with its corpus in public_repository and the
// planted theme with its corpus in planted_repository, both written in cohere. Node has no tailwindcss
// of its own here, so -resolve-root names any directory whose node_modules holds tailwindcss 4.3.3,
// which records nothing of its own in the output:
//
//	go run ./command/cohere-dev exec -- go run ./internal/lint/rules/tailwind/tools/generate_class_order \
//	    -resolve-root $R
//
// # Why this tool exists next to six that look like it
//
// Each landed component has a `generate_*` of its own and each captures that component's inputs
// and outputs. This one captures neither: it captures a *class name* and Tailwind's answer, and
// nothing about the path between them. That is the whole distinction. A component fixture supplies a
// value the JavaScript side has already decoded, which is correct for testing the component and
// steps over the seam between components. `segment` is the recorded precedent: verified only
// through `InferDataType`, which launders its errors, so mutations to it changed nothing any test
// could see. A seam reachable only through a fixture that has already crossed it has the same hole.
//
// # One fixture, three scripts, two design systems
//
// The Go side needs three things per design system and two of them already have proven extractors
// owned by other tasks:
//
//   - `generate_descriptors/extract.mjs --json` writes the descriptor table, the readings.
//   - `generate_descriptor_table/context.mjs` writes the namespaces, the namespace keys, the
//     property order and the per-declaration roots.
//   - `enumerate.mjs`, here, writes the corpus and the registration tables `ParseCandidate` asks
//     about.
//
// This command runs all three per system and folds them into one file. It does not reimplement the
// first two. Copying their logic would create a second definition of the descriptor table that
// drifts from the first, and the drift would surface here as a differential finding pointing at the
// Go port, which is the most expensive possible way to discover a copy-paste.
//
// A system whose tables are already committed as fixtures of their own, the public theme's
// descriptor_table_public and descriptor_context_public, names them instead of carrying a second
// copy, and this command checks that what the extractors write now is what those files hold.
//
// The table is per repository by construction (`keysByNamespace` is keyed on that repository's own
// `@theme`), so the fixture has one per system rather than one shared. That is the defect the
// whole port exists to fix, and a fixture that carried a single table would reproduce it inside the
// instrument built to detect it.
//
// # -check
//
// Regenerates and fails when any committed part differs from what the document splits into now, or a
// part is left past them, so a Tailwind upgrade that changes any
// reading shows up as a failing gate rather than a silent behaviour change. Like every other
// `generate_*`, nothing invokes it automatically; it is a manual gate.
//
// Node is required to produce the fixture and never to use it.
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

func main() {
	systems := flag.String(
		"systems",
		"",
		"path to a JSON array of {name, path, corpusRoot} naming the design systems to measure, path a stylesheet and corpusRoot the tree its corpus is harvested from, each absolute or relative to the working directory (default: systems.json next to this command, which names the public and planted themes and their generated trees relative to the repository root)",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "classorder_fixtures"),
		"the directory to write the fixture's parts into",
	)
	resolveRoot := flag.String(
		"resolve-root",
		"",
		"a directory whose node_modules holds tailwindcss, for a theme with no install above it (default: each theme's own directory)",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	toolDirectory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "locating this tool: %v\n", toolDirectoryError)
		os.Exit(1)
	}
	systemsPath := *systems
	if systemsPath == "" {
		systemsPath = filepath.Join(toolDirectory, "systems.json")
	}

	generated, summary, buildError := build(toolDirectory, systemsPath, *resolveRoot)
	if buildError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "build: %v\n", buildError)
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

	// Printed per system rather than totalled. Two numbers that differ say more than one number that
	// does not, and the per-repository difference is the measurement this whole port argues from. That
	// the two systems still diverge is asserted by TestClassOrderDifferential, over the readings oracles.
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(os.Stderr, "wrote %s (%.1f MB in %d parts): tailwind %s, %d design systems\n",
		*output, float64(len(generated))/(1024*1024), len(parts), summary.TailwindVersion, len(summary.Systems))
	for _, system := range summary.Systems {
		// Ignored: the rest of the same summary, which changes nothing already written.
		fmt.Fprintf(os.Stderr,
			"  %s: %d corpus classes (%d Tailwind nulls), %d distinct readings, %d utility roots\n",
			system.Name, system.Counts.CorpusClasses, system.Counts.CorpusNullReadings,
			system.Counts.DistinctReadings, len(system.Registration.UtilityRoots),
		)
	}
}

// systemDefinition is one entry of systems.json.
type systemDefinition struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// CorpusRoot is the tree the corpus is harvested from. Given rather than derived, because the
	// derived one is four directories up from the stylesheet, which is right for a repository's
	// `app/_theme/styles/theme.css` and arbitrary for a theme under testdata. Empty derives it.
	CorpusRoot string `json:"corpusRoot,omitempty"`
	// DescriptorTable and Context, when given, are the system's tables already committed as fixtures of
	// their own, parts under a directory and one file, relative to the repository root. The system then
	// names them rather than carrying a copy, once the extractors are checked to write what they hold.
	DescriptorTable string `json:"descriptorTable,omitempty"`
	Context         string `json:"context,omitempty"`
}

// fixture is the file this command writes.
type fixture struct {
	// TailwindVersion is Tailwind every system was measured against. A single field rather than
	// one per system, because a fixture spanning two Tailwind versions would report version skew as
	// a port defect, and the build refuses to produce one.
	TailwindVersion string `json:"tailwindVersion"`
	// GroundTruth names the API the readings came from, so a reader knows the answers are
	// `compileAstNodes` and not the weaker public `getClassOrder`.
	GroundTruth string          `json:"groundTruth"`
	Systems     []fixtureSystem `json:"systems"`
}

type fixtureSystem struct {
	Name               string          `json:"name"`
	EntryPoint         string          `json:"entryPoint"`
	TailwindVersion    string          `json:"tailwindVersion"`
	CorpusRoot         string          `json:"corpusRoot"`
	Counts             fixtureCounts   `json:"counts"`
	CorpusNullExamples []string        `json:"corpusNullExamples"`
	Registration       registration    `json:"registration"`
	Readings           json.RawMessage `json:"readings"`
	CorpusCases        json.RawMessage `json:"corpusCases"`
	// DescriptorTable and Context are the per-repository halves, produced by the two extractors this
	// command orchestrates rather than reimplements, for a system whose tables are not fixtures of their
	// own. DescriptorTableFixture and ContextFixture name those fixtures for a system whose are.
	DescriptorTable        json.RawMessage `json:"descriptorTable,omitempty"`
	Context                json.RawMessage `json:"context,omitempty"`
	DescriptorTableFixture string          `json:"descriptorTableFixture,omitempty"`
	ContextFixture         string          `json:"contextFixture,omitempty"`
}

type fixtureCounts struct {
	CorpusOccurrences  int `json:"corpusOccurrences"`
	CorpusClasses      int `json:"corpusClasses"`
	CorpusNullReadings int `json:"corpusNullReadings"`
	DistinctReadings   int `json:"distinctReadings"`
}

type registration struct {
	Prefix       string                     `json:"prefix"`
	UtilityRoots map[string][]string        `json:"utilityRoots"`
	VariantRoots map[string]json.RawMessage `json:"variantRoots"`
}

// build runs the three scripts per design system and folds the results into one fixture.
//
// resolveRoot, when not empty, is handed to every script as `--resolve-root`, so all three load the
// same Tailwind install for a theme with none above it.
func build(toolDirectory, systemsPath, resolveRoot string) ([]byte, fixture, error) {
	definitionBytes, readError := os.ReadFile(systemsPath)
	if readError != nil {
		return nil, fixture{}, fmt.Errorf("read %s: %w", systemsPath, readError)
	}
	var definitions []systemDefinition
	if decodeError := json.Unmarshal(definitionBytes, &definitions); decodeError != nil {
		return nil, fixture{}, fmt.Errorf("parse %s: %w", systemsPath, decodeError)
	}
	if len(definitions) < 2 {
		// The floor is two and it is not a preference. One design system is not a population, and
		// per-repository divergence is unobservable from inside a single repository.
		return nil, fixture{}, fmt.Errorf(
			"%s names %d design systems; at least two are required, since one is not a population",
			systemsPath,
			len(definitions),
		)
	}

	// The populations, the registration tables and the cross-system divergence, in one pass so that
	// both systems are read from the same process and cannot drift between two.
	var resolveRootArguments []string
	if resolveRoot != "" {
		resolveRootArguments = []string{"--resolve-root", resolveRoot}
	}
	enumerated, runNodeError := runNode(
		filepath.Join(toolDirectory, "enumerate.mjs"),
		append([]string{systemsPath}, resolveRootArguments...)...,
	)
	if runNodeError != nil {
		return nil, fixture{}, runNodeError
	}
	var built fixture
	if decodeError := json.Unmarshal(enumerated, &built); decodeError != nil {
		return nil, fixture{}, fmt.Errorf("parse enumerate.mjs output: %w", decodeError)
	}
	if len(built.Systems) != len(definitions) {
		return nil, fixture{}, fmt.Errorf(
			"enumerate.mjs returned %d systems for %d definitions",
			len(built.Systems),
			len(definitions),
		)
	}

	// The sibling extractors live beside this command under `tools/`, so they are reached from this
	// command's own directory rather than from the working directory the build was invoked from.
	toolsDirectory := filepath.Dir(toolDirectory)
	for index := range built.Systems {
		system := &built.Systems[index]

		if system.TailwindVersion != built.TailwindVersion {
			// Version skew makes every disagreement ambiguous: a class reading differently across
			// two Tailwind versions is not a finding about this repository. Refused rather than
			// recorded, because a fixture that carries the skew makes every later run argue about it.
			return nil, fixture{}, fmt.Errorf(
				"%s is on tailwind %s and %s is on %s; a differential across two Tailwind versions reports skew as a port defect",
				system.Name, system.TailwindVersion, built.Systems[0].Name, built.TailwindVersion,
			)
		}

		descriptorTablePath := filepath.Join(os.TempDir(), "classorder-table-"+system.Name+".json")
		extractArguments := append([]string{system.EntryPoint, "--json", descriptorTablePath}, resolveRootArguments...)
		// The same corpus enumerate.mjs harvested, so the extractor's own corpus floor reads the tree
		// this fixture records rather than whatever lies four directories above the stylesheet.
		if definitions[index].CorpusRoot != "" {
			extractArguments = append(extractArguments, "--corpus-root", definitions[index].CorpusRoot)
		}
		if _, runNodeError := runNode(
			filepath.Join(toolsDirectory, "generate_descriptors", "extract.mjs"),
			extractArguments...,
		); runNodeError != nil {
			return nil, fixture{}, fmt.Errorf("descriptor table for %s: %w", system.Name, runNodeError)
		}
		descriptorTable, readError := os.ReadFile(descriptorTablePath)
		if readError != nil {
			return nil, fixture{}, fmt.Errorf("read descriptor table for %s: %w", system.Name, readError)
		}
		if removeError := os.Remove(descriptorTablePath); removeError != nil {
			return nil, fixture{}, fmt.Errorf("remove %s: %w", descriptorTablePath, removeError)
		}
		context, runNodeError := runNode(
			filepath.Join(toolsDirectory, "generate_descriptor_table", "context.mjs"),
			append([]string{system.EntryPoint}, resolveRootArguments...)...,
		)
		if runNodeError != nil {
			return nil, fixture{}, fmt.Errorf("context for %s: %w", system.Name, runNodeError)
		}

		if definitions[index].DescriptorTable == "" {
			system.DescriptorTable = json.RawMessage(descriptorTable)
			system.Context = json.RawMessage(context)
			continue
		}
		committedTable, joinError := recorded.Join(definitions[index].DescriptorTable)
		if joinError != nil {
			return nil, fixture{}, fmt.Errorf("read %s: %w", definitions[index].DescriptorTable, joinError)
		}
		committedContext, readContextError := os.ReadFile(definitions[index].Context)
		if readContextError != nil {
			return nil, fixture{}, fmt.Errorf("read %s: %w", definitions[index].Context, readContextError)
		}
		for _, pair := range []struct{ name, committed, extracted string }{
			{definitions[index].DescriptorTable, string(committedTable), string(descriptorTable)},
			{definitions[index].Context, string(committedContext), string(context)},
		} {
			same, compareError := sameJson(pair.committed, pair.extracted)
			if compareError != nil {
				return nil, fixture{}, fmt.Errorf("compare %s with the extractors' output: %w", pair.name, compareError)
			}
			if !same {
				return nil, fixture{}, fmt.Errorf(
					"%s is not what the extractors write for %s now; regenerate it as "+
						"collapse/oracle_systems_test.go says, then this fixture",
					pair.name, system.Name)
			}
		}
		system.DescriptorTableFixture = filepath.Base(definitions[index].DescriptorTable) + ".json"
		system.ContextFixture = filepath.Base(definitions[index].Context)
	}

	// Re-marshalled rather than passed through, so the committed fixture has one canonical shape and
	// `-check` compares bytes that only change when an answer changed.
	encoded, encodeError := json.Marshal(built)
	if encodeError != nil {
		return nil, fixture{}, fmt.Errorf("encode fixture: %w", encodeError)
	}
	return append(encoded, '\n'), built, nil
}

// sameJson reports whether two JSON documents hold the same value, whatever their spacing and key order.
func sameJson(left string, right string) (bool, error) {
	leftCanonical, leftError := recorded.CanonicalJson(json.RawMessage(left))
	if leftError != nil {
		return false, leftError
	}
	rightCanonical, rightError := recorded.CanonicalJson(json.RawMessage(right))
	if rightError != nil {
		return false, rightError
	}
	return leftCanonical == rightCanonical, nil
}

// runNode executes one script and returns its stdout, with stderr carried into the error.
//
// stderr is deliberately not forwarded to this process's stderr on success: the extractors are
// chatty, three of them run per system, and burying this command's own per-system summary under
// their progress is how a summary stops being read.
func runNode(script string, arguments ...string) ([]byte, error) {
	command := exec.Command("node", append([]string{script}, arguments...)...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if runError := command.Run(); runError != nil {
		return nil, fmt.Errorf("node %s: %w\n%s", filepath.Base(script), runError, stderr.String())
	}
	return stdout.Bytes(), nil
}
