// Command generate_signatures writes the record TestSignatureAgreesWithTailwind holds the signature port to
// (#1mcvp3r, #fje72wc): Tailwind's signatures on the public theme, as text, beside the port's own
// classification of each class. collapse/signature_record.go says what the record holds and why.
//
// Usage, from the repository root, R being any directory whose node_modules holds tailwindcss 4.3.3:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures \
//	    -resolve-root R [-check] [-whole]
//
// It asks both sides in one run. signatures.mjs beside this file prints Tailwind's signatures for the
// listed classes and the targets into a temporary file, and the port measures the same population. The
// record is written from the two together, since which classes are compared is the port's answer and what
// they are compared to is Tailwind's.
//
// `-check` writes nothing and fails, naming each line, unless the committed record is what this run writes.
// `-whole` keeps every class's signature rather than the cut.
//
// # The cut
//
// The whole record is about 5.3 MB, nearly all of it signatures that differ from their neighbours only in a
// number or a colour. So the record keeps, for each root, the first class in name order of each signature
// shape: its signature with collapse on and with collapse off, each number read as zero, a whole number or
// a fraction, which keeps `p-0`, `p-0.5` and `p-1` and drops `p-2` beside `p-1`. A class the port leaves
// unknown is compared by its properties alone, so its shape is the properties Tailwind's signatures
// declare. The classification still covers every class.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// cutRule is how the record says which classes the cut keeps, cutClasses and signatureShape saying it
// in full.
const cutRule = "per root, the first of each signature shape, or property set for an unknown class"

func main() {
	resolveRoot := flag.String("resolve-root", "", "directory holding node_modules/tailwindcss 4.3.3")
	check := flag.Bool("check", false, "fail unless the committed record is what this run writes")
	whole := flag.Bool("whole", false, "keep every class's signature rather than the cut")
	flag.Parse()
	if *resolveRoot == "" || flag.NArg() != 0 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "usage: generate_signatures -resolve-root <dir> [-check] [-whole]")
		os.Exit(2)
	}
	if runError := run(*resolveRoot, *check, *whole); runError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_signatures: %v\n", runError)
		os.Exit(1)
	}
}

// run measures both sides and writes or checks.
func run(resolveRoot string, check bool, whole bool) error {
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
	kept, keptRule := cutClasses(measurement, answers.signatures), cutRule
	if whole {
		kept, keptRule = map[string]bool{}, "every class"
		for className := range answers.signatures {
			kept[className] = true
		}
	}
	record, recordError := tailwind.NewSignatureRecord(measurement, answers.signatures, answers.tailwindVersion,
		answers.entryPoint, dropped, kept)
	record.KeptRule = keptRule
	if recordError != nil {
		return recordError
	}
	reportDisagreements(measurement, answers.signatures, kept)

	printed := record.Format()
	summary := fmt.Sprintf("%d listed, %d targets, %d skipped, %d unknown, %d dropped, %d kept, %d bytes",
		record.ListedCount, record.TargetCount, record.SkippedCount, len(record.Unknown()), len(record.Dropped),
		len(record.Signatures), len(printed))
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

// parseAnswers reads signatures.mjs's document: the version and entry point it measured, then the listed
// classes and the targets, each with its two signatures, null where the class compiles to nothing, and the
// properties signatures.mjs read off the collapsed one. Those properties are not recorded, since the test
// reads them off the text; they are checked here against tailwind.TailwindProperties, the reading the test
// uses, so the two readings never part.
func parseAnswers(printed []byte) (tailwindAnswers, error) {
	type answer struct {
		ClassName   string `json:"className"`
		Collapsed   string `json:"collapsed"`
		Uncollapsed string `json:"uncollapsed"`
		Properties  string `json:"properties"`
	}
	var document struct {
		TailwindVersion string   `json:"tailwindVersion"`
		EntryPoint      string   `json:"entryPoint"`
		Listed          []answer `json:"listed"`
		Targets         []answer `json:"targets"`
	}
	if decodeError := json.Unmarshal(printed, &document); decodeError != nil {
		return tailwindAnswers{}, fmt.Errorf("decoding signatures.mjs's answer: %w", decodeError)
	}
	answers := tailwindAnswers{
		tailwindVersion: document.TailwindVersion,
		entryPoint:      document.EntryPoint,
		signatures:      map[string]tailwind.TailwindSignature{},
	}
	for _, population := range []struct {
		answers []answer
		names   *[]string
	}{{document.Listed, &answers.listed}, {document.Targets, &answers.targets}} {
		for _, read := range population.answers {
			if properties := tailwind.TailwindProperties(read.Collapsed); properties != read.Properties {
				return tailwindAnswers{}, fmt.Errorf("signatures.mjs reads %s as declaring [%s] and the test [%s]",
					read.ClassName, read.Properties, properties)
			}
			answers.signatures[read.ClassName] = tailwind.TailwindSignature{
				Collapsed:   read.Collapsed,
				Uncollapsed: read.Uncollapsed,
			}
			*population.names = append(*population.names, read.ClassName)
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

// cutClasses is the classes the cut keeps: per root, in name order, the first of each shape, which for a
// class the port compiles is signatureShape of both its signatures and for one it leaves unknown the
// properties Tailwind's declare.
func cutClasses(
	measurement tailwind.SignatureMeasurement,
	signatures map[string]tailwind.TailwindSignature,
) map[string]bool {
	kept := map[string]bool{}
	for _, rows := range measurement.Rows {
		seen := map[string]bool{}
		for _, row := range rows {
			answer := signatures[row.ClassName]
			shape := signatureShape(answer.Collapsed) + "\x00" + signatureShape(answer.Uncollapsed)
			if row.IsUnknown() {
				shape = "unknown\x00" + tailwind.TailwindProperties(answer.Collapsed) + "\x00" +
					tailwind.TailwindProperties(answer.Uncollapsed)
			}
			if !seen[shape] {
				seen[shape] = true
				kept[row.ClassName] = true
			}
		}
	}
	return kept
}

// signatureNumber is a number in a signature, with its fraction if it has one.
var signatureNumber = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

// signatureShape is a signature with each number written as the kind it is, zero, whole or a fraction, so
// `p-2` shares `p-1`'s shape and `p-0` and `p-0.5` each have their own.
func signatureShape(signature string) string {
	return signatureNumber.ReplaceAllStringFunc(signature, func(number string) string {
		switch {
		case strings.Trim(number, "0.") == "":
			return "<zero>"
		case strings.Contains(number, "."):
			return "<fraction>"
		}
		return "<whole>"
	})
}

// reportDisagreements says how many kept classes the port answers differently from Tailwind, which the
// record keeps as Tailwind answers them and the test then fails on, printing each beside Tailwind's.
func reportDisagreements(
	measurement tailwind.SignatureMeasurement,
	signatures map[string]tailwind.TailwindSignature,
	kept map[string]bool,
) {
	var disagreeing []string
	for _, rows := range measurement.Rows {
		for _, row := range rows {
			if kept[row.ClassName] && !row.Agrees(signatures[row.ClassName]) {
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
		"%d kept classes disagree with Tailwind, starting with %s; the test will print them beside Tailwind's\n",
		len(disagreeing), strings.Join(disagreeing[:min(len(disagreeing), 10)], " "))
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
