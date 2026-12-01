// Command generate_variant captures how Tailwind itself orders variants, so that the Go port in
// internal/typescript_language/rules/tailwind/collapse/variant.go is tested against measurements rather than against a
// reading of the TypeScript source.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_variant \
//	    -package-root <tailwindcss package> [-corpus <corpus.json>] [-output <directory>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// the Node side prints is cut by recorded.Split into part_<n>.json files in the -output directory,
// collapse/testdata/variant_fixtures by default, which the tests read back through recorded.Join.
//
// The distinction this tool enforces is the one generate_theme enforces, and for this component
// it lands on `getVariantOrder`. Reading `variants.ts` suggests every variant holds a fixed
// position, and cohere has shipped a 145-entry table of exactly that shape. Asking Tailwind says
// the position is assigned per run over only the variants that were parsed, densely, with ties
// collapsed: `hover` is index 0 in a run that parsed two variants and index 1 in a run that parsed
// six. No static table can represent that, and a port built from one agrees with Tailwind on any
// corpus whose variant set happens to match the table's and diverges silently on every other.
//
// `-corpus` names a JSON array of `{name, path, sourceRoot}`. The stylesheet at `path` is what
// Tailwind loads; `sourceRoot` is the tree this tool harvests class lists from, so the fixture
// answers for lists written across a whole repository rather than only the ones a test author
// thought to invent. Both repositories in the default corpus declare their own
// `@custom-variant dark`, which is the per-repository fact the whole port exists to respect. A
// `sourceRoot` is a plain path, absolute or relative to this repository's root; a `<name>:` spelling,
// which once named a checkout through the environment, is refused with an error that asks for the
// checkout's path.
//
// A repository's lists are answered, never copied. For each list the fixture records only what a test
// reads of Tailwind's answer and cannot work out from another field: the sorted order, as places in the
// list, and each class's mask with the variants Tailwind parsed for it. Beside them it records
// class_lists.Sha256 of the lists, and the tests read the lists themselves from the committed tree
// through class_lists, the harvest this tool runs. `-max-class-lists` keeps the first 18 of each tree,
// the fewest that still catch every mutant the full 1,200 caught (#1mcvp3r); the tree keeps every list,
// and the placement measurements read it whole.
//
// `-check` regenerates and fails when any committed part differs from what the document splits into now, or a part is
// left past them, which is what makes a Tailwind upgrade that changes variant ordering show up as a failing gate
// instead of a silent behaviour change. Like the other internal/typescript_language/rules/tailwind/tools/generate_*
// tools, nothing invokes it automatically; it is a manual gate.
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
	"regexp"

	"github.com/system-inc/cohere/internal/testing/recorded"
	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/tools/class_lists"
)

func main() {
	packageRoot := flag.String(
		"package-root",
		"",
		"path to the tailwindcss package root (the directory holding package.json)",
	)
	corpusFile := flag.String(
		"corpus",
		"",
		"path to a JSON array of {name, path, sourceRoot} naming real repositories to include",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "variant_fixtures"),
		"the directory to write the fixture's parts into",
	)
	maximumClassLists := flag.Int("max-class-lists", 18, "how many harvested class lists to answer per repository")
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *packageRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-package-root is required")
		os.Exit(2)
	}

	generated, enumerateError := enumerate(*packageRoot, *corpusFile, *maximumClassLists)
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

	var summary struct {
		TailwindVersion     string `json:"tailwindVersion"`
		SyntheticCaseCount  int    `json:"syntheticCaseCount"`
		RepositoryCaseCount int    `json:"repositoryCaseCount"`
		Cases               []struct {
			Name     string `json:"name"`
			Source   string `json:"source"`
			Registry struct {
				Entries []struct {
					Name string `json:"name"`
				} `json:"entries"`
			} `json:"registry"`
			// A list's answer carries one mask per class, so its masks count the classes it answers.
			ClassLists []struct {
				Masks []json.RawMessage `json:"masks"`
			} `json:"classLists"`
		} `json:"cases"`
	}
	if decodeError := json.Unmarshal(generated, &summary); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "summarize: %v\n", decodeError)
		os.Exit(1)
	}

	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"wrote %s in %d parts: tailwind %s, %d synthetic and %d repository cases\n",
		*output, len(parts), summary.TailwindVersion, summary.SyntheticCaseCount, summary.RepositoryCaseCount,
	)
	// The per-repository line is what the divergence question argues from: two repositories'
	// registries differ, and the count of real class lists is the population any agreement
	// percentage is a percentage of.
	for _, aCase := range summary.Cases {
		if aCase.Source != "repository" {
			continue
		}
		if len(aCase.Registry.Entries) > 0 {
			// Ignored: the rest of the same summary, which changes nothing already written.
			fmt.Fprintf(os.Stderr, "  %s: %d registered variants\n", aCase.Name, len(aCase.Registry.Entries))
		}
		if len(aCase.ClassLists) > 0 {
			classes := 0
			for _, classList := range aCase.ClassLists {
				classes += len(classList.Masks)
			}
			// Ignored: the rest of the same summary, which changes nothing already written.
			fmt.Fprintf(os.Stderr, "  %s: %d class lists, %d classes\n", aCase.Name, len(aCase.ClassLists), classes)
		}
	}
}

// corpusEntry is one repository in the corpus file.
type corpusEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// SourceRoot is the tree real class lists are harvested from. Separate from Path because the
	// stylesheet Tailwind loads lives inside the tree rather than beside it.
	SourceRoot string `json:"sourceRoot"`
	// ClassLists is filled in by this tool and read by the Node side.
	ClassLists [][]string `json:"classLists,omitempty"`
	// ClassListsSha256 is class_lists.Sha256 of ClassLists, which the Node side records in place of the
	// lists, so a test that reads them from the tree knows it read the ones Tailwind answered.
	ClassListsSha256 string `json:"classListsSha256,omitempty"`
}

// enumerate harvests the corpus, runs the Node side, and returns its JSON.
//
// Tailwind is JavaScript and there is no faithful way to ask it these questions from Go. The
// boundary is here, at generation time, and never at lint time: the committed fixture is what the
// test reads.
func enumerate(packageRoot, corpusPath string, maximumClassLists int) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	arguments := []string{script, packageRoot}

	if corpusPath != "" {
		entries, readCorpusError := readCorpus(corpusPath, maximumClassLists)
		if readCorpusError != nil {
			return nil, readCorpusError
		}
		harvested, encodeError := json.Marshal(entries)
		if encodeError != nil {
			return nil, fmt.Errorf("marshal harvested corpus: %w", encodeError)
		}
		// Written beside the script rather than passed as an argument, because a repository's
		// harvested class lists run to megabytes and an argv that size is a portability question
		// nobody should have to think about while reading a fixture.
		harvestedPath := filepath.Join(directory, "corpus.harvested.json")
		if writeError := os.WriteFile(harvestedPath, harvested, 0o644); writeError != nil {
			return nil, fmt.Errorf("write harvested corpus: %w", writeError)
		}
		// Ignored: a harvested corpus left behind fails nothing, and the next run writes over it.
		defer os.Remove(harvestedPath)
		arguments = append(arguments, harvestedPath)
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

// readCorpus loads the corpus file and fills each entry's class lists from its source tree.
func readCorpus(corpusPath string, maximumClassLists int) ([]corpusEntry, error) {
	raw, readError := os.ReadFile(corpusPath)
	if readError != nil {
		return nil, fmt.Errorf("read corpus: %w", readError)
	}

	var entries []corpusEntry
	if decodeError := json.Unmarshal(raw, &entries); decodeError != nil {
		return nil, fmt.Errorf("parse corpus: %w", decodeError)
	}

	for index := range entries {
		if entries[index].SourceRoot == "" {
			continue
		}
		sourceRoot, locateError := locateSourceRoot(entries[index].SourceRoot)
		if locateError != nil {
			return nil, fmt.Errorf("harvest %s: %w", entries[index].Name, locateError)
		}
		classLists, harvestClassListsError := class_lists.Harvest(sourceRoot, maximumClassLists)
		if harvestClassListsError != nil {
			return nil, fmt.Errorf("harvest %s: %w", entries[index].Name, harvestClassListsError)
		}
		// The located tree rather than the spelling the corpus file gave, so the Node side records it
		// relative to this repository whatever directory the tool ran from.
		entries[index].SourceRoot = sourceRoot
		entries[index].ClassLists = classLists
		entries[index].ClassListsSha256 = class_lists.Sha256(classLists)
	}

	return entries, nil
}

// spelledCheckoutPattern is the `<name>:<path>` spelling that once named a checkout outside this
// repository by a name the environment resolved. A name is a word, never one letter, so a Windows drive
// letter is not one.
var spelledCheckoutPattern = regexp.MustCompile(`^[a-z][a-z0-9-]+:`)

// locateSourceRoot is the tree a corpus entry's sourceRoot names: an absolute path as given, and a
// relative one against this repository's root, so the corpus file reads the same from any directory.
func locateSourceRoot(sourceRoot string) (string, error) {
	if spelledCheckoutPattern.MatchString(sourceRoot) {
		return "", fmt.Errorf(
			"%s names a checkout by a name, which nothing resolves now: give the checkout's path, absolute or "+
				"relative to this repository's root",
			sourceRoot,
		)
	}
	if filepath.IsAbs(sourceRoot) {
		return sourceRoot, nil
	}
	root, rootError := repository.Root()
	if rootError != nil {
		return "", rootError
	}
	return filepath.Join(root, filepath.FromSlash(sourceRoot)), nil
}
