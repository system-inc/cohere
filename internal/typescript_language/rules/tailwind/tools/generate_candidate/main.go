// Command generate_candidate captures candidate readings from the real Tailwind candidate parser, so that the Go port
// in internal/typescript_language/rules/tailwind/collapse/candidate.go is tested against measurements rather than
// against a reading of the TypeScript source.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_candidate \
//	    -package-root <tailwindcss package> [-corpus-root <repo>] [-theme-entry <entry.css>] [-output <directory>] \
//	    [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// the Node side prints is cut by recorded.Split into part_<n>.json files in the -output directory,
// collapse/testdata/candidate_fixtures by default, which the tests read back through recorded.Join.
//
// The committed fixture is captured on the planted theme, with its repository classes harvested from
// the tree generated beside it, both written in cohere, from the repository root. $R is any
// directory whose node_modules holds tailwindcss 4.3.3:
//
//	go run ./command/cohere-dev exec -- \
//	    go run ./internal/typescript_language/rules/tailwind/tools/generate_candidate \
//	    -package-root $R/node_modules/tailwindcss \
//	    -corpus-root internal/typescript_language/rules/tailwind/collapse/testdata/planted_repository/source \
//	    -theme-entry internal/typescript_language/rules/tailwind/collapse/testdata/planted_repository/styles/theme.css
//
// The theme's own roots it must find are named in enumerate.mjs as its markers.
//
// The distinction this tool enforces is order. `parseCandidate` is a generator, roughly a fifth of
// the classes a real repository writes yield more than one candidate, and the first that compiles
// wins. A port that yields the same set in a different order produces a different final answer with
// no error raised anywhere. `border-b` is the case that names it: `border-b` as an exact functional
// root comes first, `border` with the named value `b` second. A fixture that recorded candidates as
// an unordered set would agree with a port that had them backwards.
//
// The test also needs the design system's own tables, because `parseCandidate` is not a pure
// function of its input: it asks `utilities.has`, `variants.has`, `variants.kind` and
// `variants.compoundsWith`, and those answers come from this repository's `@theme` and `@utility`
// blocks as much as from the framework. Answering from them is what makes the Go test a test of the
// parser rather than of a hand-typed stub. They are recorded once, as classorder_fixtures' registration
// for the system whose entry point this capture names, and this tool fails unless the tables Node
// measured here are those (#1mcvp3r), so candidate_test.go reads that copy.
//
// The repository classes are the tree's corpus as collapse.ReadingsCorpusPopulation reads it, the same
// scan the readings oracle reads it by, handed to Node as a list. enumerate.mjs says which of them the
// fixture keeps and why: the cut was measured by mutants, not guessed.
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
	"reflect"

	"github.com/system-inc/cohere/internal/testing/recorded"
	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

func main() {
	packageRoot := flag.String(
		"package-root",
		"",
		"path to the tailwindcss package root (the directory holding package.json)",
	)
	corpusRoot := flag.String("corpus-root", "", "path to a repository to scan for the classes it actually writes")
	themeEntry := flag.String(
		"theme-entry",
		"",
		"path to the repository's CSS entry point, so its own @utility and @theme blocks are in the tables",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "candidate_fixtures"),
		"the directory to write the fixture's parts into",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *packageRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-package-root is required")
		os.Exit(2)
	}

	generated, enumerateError := generate(*packageRoot, *corpusRoot, *themeEntry)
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
		TailwindVersion          string            `json:"tailwindVersion"`
		ThemeEntry               *string           `json:"themeEntry"`
		UtilityRootCount         int               `json:"utilityRootCount"`
		VariantRootCount         int               `json:"variantRootCount"`
		CorpusClassCount         int               `json:"corpusClassCount"`
		RepositoryClassCount     int               `json:"repositoryClassCount"`
		AmbiguousCount           int               `json:"ambiguousCount"`
		AmbiguousRepositoryCount int               `json:"ambiguousRepositoryCount"`
		Cases                    []json.RawMessage `json:"cases"`
	}
	if decodeError := json.Unmarshal(generated, &summary); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "summarize: %v\n", decodeError)
		os.Exit(1)
	}

	entry := "framework defaults only"
	if summary.ThemeEntry != nil {
		entry = *summary.ThemeEntry
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"wrote %s: tailwind %s via %s, %d utility roots and %d variant roots; "+
			"%d classes read, of which %d yield more than one candidate; "+
			"%d of the corpus's %d classes kept, %d of them ambiguous\n",
		*output,
		summary.TailwindVersion,
		entry,
		summary.UtilityRootCount,
		summary.VariantRootCount,
		len(summary.Cases),
		summary.AmbiguousCount,
		summary.RepositoryClassCount,
		summary.CorpusClassCount,
		summary.AmbiguousRepositoryCount,
	)
}

// classOrderFixture is where the registration tables are recorded, one system per theme entry point.
var classOrderFixture = filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata",
	"classorder_fixtures")

// generate builds the corpus, runs the Node side over it, holds the tables it measured to the recorded
// registration, and returns the fixture without them.
func generate(packageRoot, corpusRoot, themeEntry string) ([]byte, error) {
	corpusList := ""
	if corpusRoot != "" {
		corpus, corpusError := tailwind.ReadingsCorpusPopulation(corpusRoot)
		if corpusError != nil {
			return nil, corpusError
		}
		scratch, scratchError := os.MkdirTemp("", "generate-candidate-")
		if scratchError != nil {
			return nil, scratchError
		}
		corpusList = filepath.Join(scratch, "corpus.json")
		defer func() {
			// Ignored: a temporary file left behind is the system's to clear, and the fixture is unaffected.
			_ = os.Remove(corpusList)
			// Ignored: as above, and a directory still holding a file it could not remove stays with it.
			_ = os.Remove(scratch)
		}()
		encoded, encodeError := json.Marshal(corpus)
		if encodeError != nil {
			return nil, encodeError
		}
		if writeError := os.WriteFile(corpusList, encoded, 0o644); writeError != nil {
			return nil, writeError
		}
	}

	measured, enumerateError := enumerate(packageRoot, corpusList, themeEntry)
	if enumerateError != nil {
		return nil, enumerateError
	}
	var document struct {
		TailwindVersion             string          `json:"tailwindVersion"`
		CandidateResolvedByIdentity bool            `json:"parseCandidateResolvedByIdentity"`
		ThemeEntry                  *string         `json:"themeEntry"`
		UtilityRootCount            int             `json:"utilityRootCount"`
		VariantRootCount            int             `json:"variantRootCount"`
		RepositoryUtilityMarkers    json.RawMessage `json:"repositoryUtilityMarkers"`
		RepositoryVariantMarkers    json.RawMessage `json:"repositoryVariantMarkers"`
		CorpusClassCount            int             `json:"corpusClassCount"`
		RepositoryClassCount        int             `json:"repositoryClassCount"`
		AmbiguousCount              int             `json:"ambiguousCount"`
		AmbiguousRepositoryCount    int             `json:"ambiguousRepositoryCount"`
		UtilityRoots                json.RawMessage `json:"utilityRoots,omitempty"`
		VariantRoots                json.RawMessage `json:"variantRoots,omitempty"`
		CompoundsForSelectorsProbes json.RawMessage `json:"compoundsForSelectorsProbes"`
		Cases                       json.RawMessage `json:"cases"`
	}
	if decodeError := json.Unmarshal(measured, &document); decodeError != nil {
		return nil, fmt.Errorf("decoding the capture: %w", decodeError)
	}
	recordError := holdToRecordedRegistration(themeEntry, document.UtilityRoots, document.VariantRoots)
	if recordError != nil {
		return nil, recordError
	}
	document.UtilityRoots, document.VariantRoots = nil, nil
	return json.Marshal(document)
}

// variantRegistration is one variant root's registration, as both the capture and the recorded copy hold it.
type variantRegistration struct {
	Kind          string `json:"kind"`
	Compounds     int    `json:"compounds"`
	CompoundsWith int    `json:"compoundsWith"`
}

// holdToRecordedRegistration fails unless the tables Node measured are classorder_fixtures' registration
// for the system whose entry point is themeEntry, which is the copy candidate_test.go answers from.
func holdToRecordedRegistration(themeEntry string, utilityRoots, variantRoots json.RawMessage) error {
	joined, joinError := recorded.Join(classOrderFixture)
	if joinError != nil {
		return fmt.Errorf("reading %s: %w", classOrderFixture, joinError)
	}
	var fixture struct {
		Systems []struct {
			EntryPoint   string `json:"entryPoint"`
			Registration struct {
				UtilityRoots map[string][]string            `json:"utilityRoots"`
				VariantRoots map[string]variantRegistration `json:"variantRoots"`
			} `json:"registration"`
		} `json:"systems"`
	}
	if decodeError := json.Unmarshal(joined, &fixture); decodeError != nil {
		return fmt.Errorf("decoding %s: %w", classOrderFixture, decodeError)
	}
	var measured struct {
		UtilityRoots map[string][]string            `json:"utilityRoots"`
		VariantRoots map[string]variantRegistration `json:"variantRoots"`
	}
	measured.UtilityRoots = map[string][]string{}
	measured.VariantRoots = map[string]variantRegistration{}
	if decodeError := json.Unmarshal(utilityRoots, &measured.UtilityRoots); decodeError != nil {
		return fmt.Errorf("decoding the measured utility roots: %w", decodeError)
	}
	if decodeError := json.Unmarshal(variantRoots, &measured.VariantRoots); decodeError != nil {
		return fmt.Errorf("decoding the measured variant roots: %w", decodeError)
	}
	for _, system := range fixture.Systems {
		if system.EntryPoint != filepath.ToSlash(themeEntry) {
			continue
		}
		if !reflect.DeepEqual(system.Registration.UtilityRoots, measured.UtilityRoots) ||
			!reflect.DeepEqual(system.Registration.VariantRoots, measured.VariantRoots) {
			return fmt.Errorf("the tables measured on %s differ from the registration %s records for it; "+
				"regenerate that fixture first", themeEntry, classOrderFixture)
		}
		return nil
	}
	return fmt.Errorf("%s records no system with the entry point %s, and the registration is read from there",
		classOrderFixture, themeEntry)
}

// enumerate runs the Node side and returns its JSON.
//
// Tailwind is JavaScript and there is no faithful way to ask it these questions from Go. The
// boundary is here, at generation time, and never at lint time: the committed fixture is what the
// test reads.
func enumerate(packageRoot, corpusList, themeEntry string) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	// The Node side reads its arguments positionally, so an empty corpus list still has to occupy
	// its slot when a theme entry follows it.
	arguments := []string{script, packageRoot, corpusList, themeEntry}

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
