// Command generate_signatures writes the record TestSignatureAgreesWithTailwind holds the signature port to
// (#1mcvp3r): Tailwind's signatures on the public theme, by digest per root, beside the port's own
// classification of each class. collapse/signature_record.go says what the record holds and why.
//
// Usage, from the repository root, R being any directory whose node_modules holds tailwindcss 4.3.3:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures \
//	    -resolve-root R [-check | -root <root>]
//
// It asks both sides in one run. signatures.mjs beside this file prints Tailwind's hashes and property sets
// for the listed classes and the targets into a temporary file, and the port measures the same population.
// The record is written from the two together, since which rows are digested is the port's answer and what
// they are digested from is Tailwind's.
//
// `-check` writes nothing and fails, naming each line, unless the committed record is what this run writes.
// `-root` writes nothing and prints one root's rows, Tailwind's line beside the port's wherever they differ
// and each bounded row with its set, which is what a red digest is read against.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/recorded"
	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// The public theme the record measures, the canonical singles its targets come from, and the record, each
// relative to the repository root.
const (
	themePath            = "internal/typescript_language/rules/tailwind/collapse/testdata/public_theme/theme.css"
	canonicalSinglesPath = "internal/typescript_language/rules/tailwind/collapse/testdata/canonical_singles_public"
	recordPath           = "internal/typescript_language/rules/tailwind/collapse/testdata/signature_record_public.txt"
)

func main() {
	resolveRoot := flag.String("resolve-root", "", "directory holding node_modules/tailwindcss 4.3.3")
	check := flag.Bool("check", false, "fail unless the committed record is what this run writes")
	root := flag.String("root", "", "print one root's rows, Tailwind's beside the port's, and write nothing")
	flag.Parse()
	if *resolveRoot == "" || flag.NArg() != 0 || (*check && *root != "") {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "usage: generate_signatures -resolve-root <dir> [-check | -root <root>]")
		os.Exit(2)
	}
	if runError := run(*resolveRoot, *check, *root); runError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_signatures: %v\n", runError)
		os.Exit(1)
	}
}

// run measures both sides and writes, checks or prints.
func run(resolveRoot string, check bool, root string) error {
	targets, targetsDocument, targetsError := canonicalSingles()
	if targetsError != nil {
		return targetsError
	}
	answers, askError := askTailwind(resolveRoot, targetsDocument)
	if askError != nil {
		return askError
	}
	if answers.tailwindVersion != vendored.TailwindVersion {
		return fmt.Errorf("the tailwindcss under %s is %s and the vendored snapshot %s", resolveRoot,
			answers.tailwindVersion, vendored.TailwindVersion)
	}

	system, loadError := loadSystem()
	if loadError != nil {
		return loadError
	}
	// What the expanded list holds and Tailwind's lookup does not is what upstream dropped. A class the lookup
	// holds and the list does not is BuildClassList's to answer for, and TestClassListAgreesWithTailwind's.
	expanded := tailwind.ExpandedClassList(system)
	isExpanded := map[string]bool{}
	for _, className := range expanded {
		isExpanded[className] = true
	}
	for _, className := range answers.listed {
		if !isExpanded[className] {
			return fmt.Errorf("the lookup Tailwind built holds %s and the expanded class list does not", className)
		}
	}
	isListed := map[string]bool{}
	for _, className := range answers.listed {
		isListed[className] = true
	}
	var dropped []string
	for _, className := range expanded {
		if !isListed[className] {
			dropped = append(dropped, className)
		}
	}

	measurement := tailwind.MeasureSignatures(system, targets, dropped)
	if measurement.ListedCount != len(answers.listed) || measurement.TargetCount != len(answers.targets) {
		return fmt.Errorf("the port measures %d listed classes and %d targets, Tailwind answered %d and %d",
			measurement.ListedCount, measurement.TargetCount, len(answers.listed), len(answers.targets))
	}
	if root != "" {
		return printRoot(root, measurement, answers.signatures)
	}
	record, recordError := tailwind.NewSignatureRecord(measurement, answers.signatures, answers.tailwindVersion,
		answers.entryPoint, dropped)
	if recordError != nil {
		return recordError
	}
	reportDisagreements(measurement, answers.signatures)

	printed := record.Format()
	summary := fmt.Sprintf("%d listed, %d targets, %d skipped, %d roots, %d sets, %d dropped",
		record.ListedCount, record.TargetCount, record.SkippedCount, len(record.Roots), len(record.Sets),
		len(record.Dropped))
	if check {
		committed, readError := os.ReadFile(recordPath)
		if readError != nil && !os.IsNotExist(readError) {
			return readError
		}
		if string(committed) == printed {
			// Ignored: the check has passed, and the exit code says so whether or not this lands.
			fmt.Fprintf(os.Stderr, "%s is up to date: %s\n", recordPath, summary)
			return nil
		}
		return fmt.Errorf("%s is stale; rerun without -check and read the diff:\n%s", recordPath,
			lineDifference(string(committed), printed))
	}
	if writeError := os.WriteFile(recordPath, []byte(printed), 0o644); writeError != nil {
		return writeError
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(os.Stderr, "wrote %s: %s\n", recordPath, summary)
	return nil
}

// canonicalSingles is the class of every case canonical_singles_public holds, and the document itself, which
// signatures.mjs reads its targets from.
func canonicalSingles() ([]string, []byte, error) {
	document, joinError := recorded.Join(canonicalSinglesPath)
	if joinError != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", canonicalSinglesPath, joinError)
	}
	var fixture struct {
		Cases []struct {
			ClassName string `json:"className"`
		} `json:"cases"`
	}
	if decodeError := json.Unmarshal(document, &fixture); decodeError != nil {
		return nil, nil, fmt.Errorf("decoding %s: %w", canonicalSinglesPath, decodeError)
	}
	targets := make([]string, 0, len(fixture.Cases))
	for _, testCase := range fixture.Cases {
		targets = append(targets, testCase.ClassName)
	}
	return targets, document, nil
}

// tailwindAnswers is what signatures.mjs printed: the version and entry point it measured, the listed classes
// and the targets in its order, and every class's answer.
type tailwindAnswers struct {
	tailwindVersion string
	entryPoint      string
	listed          []string
	targets         []string
	signatures      map[string]tailwind.TailwindSignature
}

// askTailwind runs signatures.mjs over the public theme, its targets read from a temporary copy of
// targetsDocument and its answer written to a temporary file, both removed before this returns.
func askTailwind(resolveRoot string, targetsDocument []byte) (tailwindAnswers, error) {
	directory, directoryError := toolDirectory()
	if directoryError != nil {
		return tailwindAnswers{}, directoryError
	}
	scratch, scratchError := os.MkdirTemp("", "generate-signatures-")
	if scratchError != nil {
		return tailwindAnswers{}, scratchError
	}
	targetsFile := filepath.Join(scratch, "canonical_singles.json")
	answerFile := filepath.Join(scratch, "signatures.json")
	defer func() {
		// Ignored: a temporary file left behind is the system's to clear, and the record is unaffected.
		_ = os.Remove(targetsFile)
		// Ignored: as above, the answer is already read or the run already failed.
		_ = os.Remove(answerFile)
		// Ignored: as above, and a directory still holding a file it could not remove stays with it.
		_ = os.Remove(scratch)
	}()
	if writeError := os.WriteFile(targetsFile, targetsDocument, 0o644); writeError != nil {
		return tailwindAnswers{}, writeError
	}
	answer, createError := os.Create(answerFile)
	if createError != nil {
		return tailwindAnswers{}, createError
	}
	command := exec.Command("node", filepath.Join(directory, "signatures.mjs"), themePath,
		"--resolve-root", resolveRoot, "--targets", targetsFile)
	command.Stdout = answer
	command.Stderr = os.Stderr
	runError := command.Run()
	closeError := answer.Close()
	if runError != nil {
		return tailwindAnswers{}, fmt.Errorf("asking Tailwind for its signatures: %w", runError)
	}
	if closeError != nil {
		return tailwindAnswers{}, closeError
	}
	printed, readError := os.ReadFile(answerFile)
	if readError != nil {
		return tailwindAnswers{}, readError
	}
	return parseAnswers(printed)
}

// parseAnswers reads signatures.mjs's document: a header naming the version and entry point, `# listed`
// and its lines, then `# targets` and its lines, each line a class, its two hashes and its properties.
func parseAnswers(printed []byte) (tailwindAnswers, error) {
	var document struct {
		Lines []string `json:"lines"`
	}
	if decodeError := json.Unmarshal(printed, &document); decodeError != nil {
		return tailwindAnswers{}, fmt.Errorf("decoding signatures.mjs's answer: %w", decodeError)
	}
	answers := tailwindAnswers{signatures: map[string]tailwind.TailwindSignature{}}
	isTarget := false
	for _, line := range document.Lines {
		if header, isHeader := strings.CutPrefix(line, "# "); isHeader {
			if rest, found := strings.CutPrefix(header, "tailwind "); found {
				answers.tailwindVersion, answers.entryPoint, _ = strings.Cut(rest, " entry ")
			}
			isTarget = isTarget || header == "targets"
			continue
		}
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			return tailwindAnswers{}, fmt.Errorf("signatures.mjs printed a malformed line %q", line)
		}
		answers.signatures[fields[0]] = tailwind.TailwindSignature{
			Collapsed:   fields[1],
			Uncollapsed: fields[2],
			Properties:  fields[3],
		}
		if isTarget {
			answers.targets = append(answers.targets, fields[0])
		} else {
			answers.listed = append(answers.listed, fields[0])
		}
	}
	if answers.entryPoint == "" || len(answers.listed) == 0 {
		return tailwindAnswers{}, fmt.Errorf("signatures.mjs named no entry point or listed no classes")
	}
	return answers, nil
}

// loadSystem loads the public theme over the vendored tailwindcss, as the test does.
func loadSystem() (*tailwind.LoadedDesignSystem, error) {
	entryPoint, entryError := filepath.Abs(themePath)
	if entryError != nil {
		return nil, entryError
	}
	packageRoot, packageError := vendored.TailwindPackageRoot()
	if packageError != nil {
		return nil, packageError
	}
	system, loadError := tailwind.LoadDesignSystem(tailwind.LoadOptions{
		EntryPoint:          entryPoint,
		TailwindPackageRoot: packageRoot,
	})
	if loadError != nil {
		return nil, fmt.Errorf("loading %s: %w", themePath, loadError)
	}
	return system, nil
}

// reportDisagreements says how many digested rows the port answers differently from Tailwind, which the
// record keeps as Tailwind answers them and the test then fails on, naming their roots.
func reportDisagreements(measurement tailwind.SignatureMeasurement, signatures map[string]tailwind.TailwindSignature) {
	var disagreeing []string
	for _, rows := range measurement.Rows {
		for _, row := range rows {
			if !row.IsUnknown() && row.Line() != row.TailwindLine(signatures[row.ClassName]) {
				disagreeing = append(disagreeing, row.ClassName)
			}
		}
	}
	if len(disagreeing) == 0 {
		return
	}
	slices.Sort(disagreeing)
	// Ignored: a warning about a record already written, which the test repeats if it does not land here.
	fmt.Fprintf(os.Stderr,
		"%d digested rows disagree with Tailwind, starting with %s; the test will name their roots\n",
		len(disagreeing), strings.Join(disagreeing[:min(len(disagreeing), 10)], " "))
}

// printRoot prints one root's rows: a bounded row with its property set, and a digested row whose line
// differs as Tailwind's line, `-`, and the port's, `+`.
func printRoot(root string, measurement tailwind.SignatureMeasurement,
	signatures map[string]tailwind.TailwindSignature) error {
	rows, measured := measurement.Rows[root]
	if !measured {
		return fmt.Errorf("the port measures no row under %s", root)
	}
	differing := 0
	var printed strings.Builder
	for _, row := range rows {
		answer := signatures[row.ClassName]
		if row.IsUnknown() {
			printed.WriteString("u " + row.ClassName + "\t" + answer.Properties + "\n")
			continue
		}
		if row.Line() != row.TailwindLine(answer) {
			differing++
			printed.WriteString("- " + row.TailwindLine(answer) + "\n+ " + row.Line() + "\n")
		}
	}
	if _, writeError := os.Stdout.WriteString(printed.String()); writeError != nil {
		return writeError
	}
	// Ignored: the rows are printed, and the count beside them is the only thing this adds.
	fmt.Fprintf(os.Stderr, "%s: %d rows, %d digested rows differ from Tailwind\n", root, len(rows), differing)
	return nil
}

// lineDifference is the lines only one of two records holds, `was` for the committed and `now` for this run's.
func lineDifference(committed string, printed string) string {
	committedLines := strings.Split(committed, "\n")
	printedLines := strings.Split(printed, "\n")
	var difference []string
	for _, line := range printedLines {
		if line != "" && !slices.Contains(committedLines, line) {
			difference = append(difference, "  now "+line)
		}
	}
	for _, line := range committedLines {
		if line != "" && !slices.Contains(printedLines, line) {
			difference = append(difference, "  was "+line)
		}
	}
	return strings.Join(difference, "\n")
}
