// Command generate_readings records the readings oracle: Tailwind's reading, `{order, count}`, for every
// class of the populations each theme's tests ask about, once per theme (#1mcvp3r).
//
// Usage, from the repository root:
//
//	go run ./command/cohere-dev exec -- go run ./internal/typescript_language/rules/tailwind/tools/generate_readings \
//	    -resolve-root $R [-themes <themes.json>] [-output <directory>] [-check]
//
// R is any directory whose node_modules holds tailwindcss 4.3.3, which records nothing of its own in the
// output. themes.json, beside this command, names each theme's stylesheet, the tree its corpus is read
// from, and the populations its tests read; the oracle for a theme is written to readings_<name> under
// -output, collapse/testdata by default, as plain parts under 50 KB (#7nf1r8v) that the tests read back
// through recorded.Join.
//
// # One question, asked once
//
// Ten fixtures once asked Tailwind for a class's reading, each over a population of its own: the
// class-order differential over the registry and each repository's corpus, the descriptor lookup over roots
// times shapes, six waves of framework roots, and more, and over their union no two answers differed. So
// the populations are built in Go, by collapse's Readings*Population, the same functions the tests call,
// and Tailwind is asked about their union once. The oracle records the populations' names, how many classes
// their union holds and its digest, the distinct readings, and each class's answer as an index into them,
// run-length encoded in the union's order. No class name is recorded: a test builds the population again
// and pairs each answer with its class by place, after checking the digest.
//
// # The populations are proven, every time
//
// Built in Go, a population could come out smaller than the one the old generators asked about, and
// nothing would notice: a test reading the oracle would pass over fewer classes. So readings.mjs builds
// every population again from Tailwind's own `getClassList()` and `parseCandidate()`, from the same root
// and shape lists this command hands it, and the corpus from the same tree, and refuses to answer unless
// each one, and their union, is the Go side's class for class and in order. The shape lists live once,
// in Go; what is checked is the Go class list, its upstream order, the Go parser's roots, and the Go
// corpus scan.
//
// `-check` regenerates and fails when any committed part differs from what the document splits into now,
// or a part is left past them. Like every generate_* tool, nothing invokes it automatically.
//
// Node is required to produce the oracle and never to use it.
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
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

func main() {
	themesFile := flag.String(
		"themes",
		"",
		"path to a JSON array of {name, path, corpusRoot, populations}, path a stylesheet and corpusRoot a tree, both relative to the repository root (default: themes.json next to this command)",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata"),
		"the directory each theme's readings_<name> directory of parts is written into",
	)
	resolveRoot := flag.String("resolve-root", "", "a directory whose node_modules holds tailwindcss 4.3.3")
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *resolveRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-resolve-root is required, since Node has no tailwindcss of its own here")
		os.Exit(2)
	}
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "locating this tool: %v\n", toolDirectoryError)
		os.Exit(1)
	}
	themesPath := *themesFile
	if themesPath == "" {
		themesPath = filepath.Join(directory, "themes.json")
	}
	themes, readThemesError := readThemes(themesPath)
	if readThemesError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "%v\n", readThemesError)
		os.Exit(1)
	}

	for _, theme := range themes {
		document, summary, buildError := buildOracle(directory, theme, *resolveRoot)
		if buildError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "%s: %v\n", theme.Name, buildError)
			os.Exit(1)
		}
		parts, splitError := recorded.Split(document, recorded.PartLimit)
		if splitError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "%s: split: %v\n", theme.Name, splitError)
			os.Exit(1)
		}
		partsDirectory := filepath.Join(*output, "readings_"+theme.Name)
		if *check {
			if checkError := recorded.CheckParts(partsDirectory, parts); checkError != nil {
				// Ignored: stderr is the last place left to say it, and the exit code says it either way.
				fmt.Fprintf(os.Stderr, "%v; rerun without -check and read the diff\n", checkError)
				os.Exit(1)
			}
			// Ignored: the check has passed, and the exit code says so whether or not this lands.
			fmt.Fprintf(os.Stderr, "%s matches Tailwind, %d parts: %s\n", partsDirectory, len(parts), summary)
			continue
		}
		if writeError := recorded.WriteParts(partsDirectory, parts); writeError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "write %s: %v\n", partsDirectory, writeError)
			os.Exit(1)
		}
		// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
		fmt.Fprintf(os.Stderr, "wrote %s in %d parts: %s\n", partsDirectory, len(parts), summary)
	}
}

// theme is one entry of themes.json.
type theme struct {
	Name string `json:"name"`
	// Path is the theme's stylesheet, relative to the repository root, which is what the oracle records.
	Path string `json:"path"`
	// CorpusRoot is the tree the theme's corpus population is read from, relative to the repository root
	// and recorded so, empty for a theme whose tests read no corpus.
	CorpusRoot string `json:"corpusRoot,omitempty"`
	// Populations are the populations the theme's tests read, names from
	// tailwindcollapse.ReadingsPopulationNames.
	Populations []string `json:"populations"`
}

// readThemes reads themes.json.
func readThemes(path string) ([]theme, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, fmt.Errorf("read %s: %w", path, readError)
	}
	var themes []theme
	if decodeError := json.Unmarshal(contents, &themes); decodeError != nil {
		return nil, fmt.Errorf("parse %s: %w", path, decodeError)
	}
	if len(themes) == 0 {
		return nil, fmt.Errorf("%s names no theme", path)
	}
	return themes, nil
}

// oracle is the document written for one theme.
type oracle struct {
	TailwindVersion string `json:"tailwindVersion"`
	// GroundTruth names where the answers came from: `compileAstNodes`, through generate_descriptors'
	// readingOf, rather than the weaker public `getClassOrder`.
	GroundTruth string `json:"groundTruth"`
	EntryPoint  string `json:"entryPoint"`
	// CorpusRoot, Populations, Classes and ClassesSha256 say which classes the answers are for, in place
	// of the classes themselves.
	CorpusRoot    string   `json:"corpusRoot,omitempty"`
	Populations   []string `json:"populations"`
	Classes       int      `json:"classes"`
	ClassesSha256 string   `json:"classesSha256"`
	// Readings are the distinct readings, in the order the union first meets them.
	Readings []json.RawMessage `json:"readings"`
	// Answers are each class's reading as `[index, run]`: the next run classes of the union read
	// Readings[index], or nothing when index is -1, which is Tailwind compiling the class to nothing.
	Answers [][2]int `json:"answers"`
}

// request is what readings.mjs is handed: the populations as Go built them, the lists they were built
// from, and their union, which is what it answers.
type request struct {
	EntryPoint       string                          `json:"entryPoint"`
	CorpusRoot       string                          `json:"corpusRoot,omitempty"`
	PopulationNames  []string                        `json:"populationNames"`
	Populations      map[string]json.RawMessage      `json:"populations"`
	DescriptorShapes descriptorShapes                `json:"descriptorShapes"`
	Waves            []tailwindcollapse.ReadingsWave `json:"waves"`
	Union            []string                        `json:"union"`
}

// descriptorShapes are the lists the descriptor population is built from.
type descriptorShapes struct {
	Arbitrary      []string `json:"arbitrary"`
	Bare           []string `json:"bare"`
	Properties     []string `json:"properties"`
	ModifierStride int      `json:"modifierStride"`
}

// response is what readings.mjs answers.
type response struct {
	TailwindVersion string            `json:"tailwindVersion"`
	EntryPoint      string            `json:"entryPoint"`
	Readings        []json.RawMessage `json:"readings"`
	Answers         []int             `json:"answers"`
}

// buildOracle builds a theme's populations in Go, has readings.mjs prove them and answer their union,
// and returns the oracle document with a one-line summary.
func buildOracle(directory string, entry theme, resolveRoot string) ([]byte, string, error) {
	packageRoot, packageRootError := vendored.TailwindPackageRoot()
	if packageRootError != nil {
		return nil, "", packageRootError
	}
	entryPoint, absoluteError := filepath.Abs(entry.Path)
	if absoluteError != nil {
		return nil, "", absoluteError
	}
	system, loadError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
		EntryPoint:          entryPoint,
		TailwindPackageRoot: packageRoot,
	})
	if loadError != nil {
		return nil, "", fmt.Errorf("load %s: %w", entry.Path, loadError)
	}
	corpusRoot := ""
	if entry.CorpusRoot != "" {
		corpusRoot, absoluteError = filepath.Abs(entry.CorpusRoot)
		if absoluteError != nil {
			return nil, "", absoluteError
		}
	}
	built, populationError := tailwindcollapse.BuildReadingsPopulations(system, entry.Populations, corpusRoot)
	if populationError != nil {
		return nil, "", populationError
	}
	union := built.Union

	populations := map[string]json.RawMessage{}
	for _, name := range entry.Populations {
		var encoded []byte
		var encodeError error
		switch name {
		case "registry":
			encoded, encodeError = json.Marshal(built.Registry)
		case "descriptor":
			encoded, encodeError = json.Marshal(built.Descriptor)
		case "corpus":
			encoded, encodeError = json.Marshal(built.Corpus)
		default:
			encoded, encodeError = json.Marshal(built.Waves[name])
		}
		if encodeError != nil {
			return nil, "", encodeError
		}
		populations[name] = encoded
	}

	encodedRequest, encodeError := json.Marshal(request{
		EntryPoint:      entry.Path,
		CorpusRoot:      filepath.ToSlash(entry.CorpusRoot),
		PopulationNames: tailwindcollapse.ReadingsPopulationNames,
		Populations:     populations,
		DescriptorShapes: descriptorShapes{
			Arbitrary:      tailwindcollapse.ReadingsDescriptorArbitraryShapes,
			Bare:           tailwindcollapse.ReadingsDescriptorBareShapes,
			Properties:     tailwindcollapse.ReadingsDescriptorProperties,
			ModifierStride: tailwindcollapse.ReadingsDescriptorModifierStride,
		},
		Waves: tailwindcollapse.ReadingsWaves,
		Union: union,
	})
	if encodeError != nil {
		return nil, "", encodeError
	}
	requestFile, createError := os.CreateTemp("", "readings-request-*.json")
	if createError != nil {
		return nil, "", createError
	}
	// Ignored: a request left behind in the temporary directory fails nothing, and the next run writes its own.
	defer os.Remove(requestFile.Name())
	if _, writeError := requestFile.Write(encodedRequest); writeError != nil {
		return nil, "", writeError
	}
	if closeError := requestFile.Close(); closeError != nil {
		return nil, "", closeError
	}

	command := exec.Command(
		"node", filepath.Join(directory, "readings.mjs"), requestFile.Name(), "--resolve-root", resolveRoot,
	)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if runError := command.Run(); runError != nil {
		return nil, "", fmt.Errorf("node readings.mjs: %w\n%s", runError, stderr.String())
	}
	// The proof, one line per population, printed so a run says what it checked as well as what it wrote.
	// Ignored: the proof already held, and a line that cannot reach the terminal changes none of it.
	fmt.Fprint(os.Stderr, stderr.String())
	var answered response
	if decodeError := json.Unmarshal(stdout.Bytes(), &answered); decodeError != nil {
		return nil, "", fmt.Errorf("parse readings.mjs output: %w", decodeError)
	}
	if len(answered.Answers) != len(union) {
		return nil, "", fmt.Errorf("readings.mjs answered %d classes of %d", len(answered.Answers), len(union))
	}

	document := oracle{
		TailwindVersion: answered.TailwindVersion,
		GroundTruth:     "compileAstNodes propertySort, via generate_descriptors' readingOf",
		EntryPoint:      answered.EntryPoint,
		CorpusRoot:      filepath.ToSlash(entry.CorpusRoot),
		Populations:     entry.Populations,
		Classes:         len(union),
		ClassesSha256:   tailwindcollapse.ReadingsPopulationSha256(union),
		Readings:        answered.Readings,
	}
	nulls := 0
	for _, answer := range answered.Answers {
		if answer < 0 {
			nulls++
		}
		last := len(document.Answers) - 1
		if last >= 0 && document.Answers[last][0] == answer {
			document.Answers[last][1]++
			continue
		}
		document.Answers = append(document.Answers, [2]int{answer, 1})
	}
	encoded, encodeOracleError := json.Marshal(document)
	if encodeOracleError != nil {
		return nil, "", encodeOracleError
	}
	summary := fmt.Sprintf("tailwind %s, %d classes (%d compile to nothing), %d distinct readings, %d runs",
		document.TailwindVersion, document.Classes, nulls, len(document.Readings), len(document.Answers))
	return append(encoded, '\n'), summary, nil
}
