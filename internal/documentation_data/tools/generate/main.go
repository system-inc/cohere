// Command generate writes the website's data (internal/documentation_data) into the module's documentation/generated/
// directory, and into internal/rule_names every language's rule names and the record of every name a TypeScript rule
// has had. A write exits 1, its files written, while the record holds a rule that is gone and not listed as retired.
// Run it from the module root:
//
//	go run ./internal/documentation_data/tools/generate                   write the files, examples read back
//	go run ./internal/documentation_data/tools/generate -capture          write the files, examples recaptured
//	go run ./internal/documentation_data/tools/generate -check            exit 1 if any is stale, examples recaptured
//	go run ./internal/documentation_data/tools/generate -check-rendering  exit 1 if a file rendered from the
//	                                                                      committed examples is stale
//
// cli.json is read from the binary's own help, so every run builds ./command/cohere into a temporary
// directory. To recapture is to rerun the lint tests with COHERE_DOCS_CAPTURE set, which takes minutes.
//
// -check always recaptures, because a check computes from source: one that read the committed examples
// back compared them with themselves and could never find one stale (#d7vx76v). It belongs where minutes
// are fine, the release's module check and CI, never the per-edit test run, whose cache a fresh capture
// directory would bust for all of internal/typescript_language/... The examples come back from the committed files only
// in the modes that say so: a write without -capture, and -check-rendering, which covers every file
// rendered from them and says on every run that the examples themselves were not recaptured.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/documentation_data"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/documentation_data/paths"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
)

// capturedPackages are the tests that assert rule cases through the harness.
const capturedPackages = "./" + capture.Root + "/..."

// verbs are the subcommands with a flag set of their own.
var verbs = []string{"rename"}

// notRecaptured is what a run that read the examples back says, every time, so nothing it prints reads as
// a verdict on the examples themselves.
const notRecaptured = "the examples were read back from " +
	paths.ExamplesDirectory +
	", not recaptured from the lint tests; -check recaptures them"

// sources is where a run reads what Build takes beyond the module's files: the binary's help and the lint
// tests' captured cases. A test swaps both, so it can run a check without building the binary or the suite.
type sources struct {
	root string
	// help returns what the binary's flag sets print. capture runs the lint tests with their cases
	// recorded into directory.
	help    func(scratch string) ([]byte, map[string][]byte, error)
	capture func(directory string) error
}

var moduleSources = sources{root: ".", help: binaryHelp, capture: captureLintTests}

// errorStale is a check that found stale files, which it has already named: exit 1 with nothing more to say.
var errorStale = errors.New("stale")

// errorUnlisted is a write whose record holds a rule that is gone and not listed as retired. The write has named it:
// exit 1 with nothing more to say.
var errorUnlisted = errors.New("unlisted")

func main() {
	// The settings reader reads the sets cohere carries only once they are installed, so this is first.
	carried_sets.Install()
	check := flag.Bool(
		"check",
		false,
		"recapture the examples from the lint tests, then report every stale file and exit 1, writing nothing (minutes)",
	)
	checkRendering := flag.Bool(
		"check-rendering",
		false,
		"report every stale file rendered from the committed examples and exit 1, writing nothing; the examples are not recaptured",
	)
	recapture := flag.Bool(
		"capture",
		false,
		"rerun the lint tests with "+capture.Variable+" set and pick the examples afresh",
	)
	flag.Parse()

	if runError := run(*check, *checkRendering, *recapture); runError != nil {
		if !errors.Is(runError, errorStale) && !errors.Is(runError, errorUnlisted) {
			// Ignored: the exit code below says the run failed even when standard error cannot.
			fmt.Fprintln(os.Stderr, runError)
		}
		os.Exit(1)
	}
}

func run(check bool, checkRendering bool, recapture bool) error {
	if check && checkRendering {
		return fmt.Errorf("-check and -check-rendering are two depths of one check; name one")
	}
	if checkRendering && recapture {
		return fmt.Errorf("-check-rendering reads the committed examples back; to recapture them, run -check")
	}
	scratch, temporaryDirectoryError := os.MkdirTemp("", "cohere-documentation-")
	if temporaryDirectoryError != nil {
		return temporaryDirectoryError
	}
	defer removeScratch(scratch)

	if check || checkRendering {
		stale, staleFilesError := staleFiles(moduleSources, scratch, check)
		if staleFilesError != nil {
			return staleFilesError
		}
		for _, path := range stale {
			if _, printError := fmt.Printf("stale: %s\n", path); printError != nil {
				return fmt.Errorf("naming a stale file: %w", printError)
			}
		}
		if checkRendering {
			if _, printError := fmt.Println(notRecaptured); printError != nil {
				return fmt.Errorf("saying the examples were not recaptured: %w", printError)
			}
		}
		if len(stale) > 0 {
			// Returned rather than exiting here, so the scratch directory is still removed.
			return errorStale
		}
		if check {
			_, printError := fmt.Println("every file is current, the examples recaptured from the lint tests")
			if printError != nil {
				return fmt.Errorf("saying every file is current: %w", printError)
			}
		}
		return nil
	}

	return writeFiles(moduleSources, scratch, recapture, os.Stdout)
}

// writeFiles writes every file under source.root that differs from what Build produces, removes every example Build no
// longer produces, and says each to output. It returns errorUnlisted, everything written, when the record holds a rule
// that is gone and not listed as retired, so a script that runs it stops there. The record keeps the name, so the next
// run says so too.
func writeFiles(source sources, scratch string, recapture bool, output io.Writer) error {
	inputs, gatherError := gather(source, scratch, recapture)
	if gatherError != nil {
		return gatherError
	}
	files, buildError := documentation_data.Build(inputs)
	if buildError != nil {
		return buildError
	}

	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		destination := filepath.Join(source.root, filepath.FromSlash(path))
		// Ignored: a file missing or unreadable is written afresh, and a write that fails returns its error below.
		existing, _ := os.ReadFile(destination)
		if bytes.Equal(existing, files[path]) {
			continue
		}
		if createDirectoryError := os.MkdirAll(filepath.Dir(destination), 0o755); createDirectoryError != nil {
			return createDirectoryError
		}
		if writeError := os.WriteFile(destination, files[path], 0o644); writeError != nil {
			return writeError
		}
		if _, printError := fmt.Fprintf(output, "wrote %s\n", path); printError != nil {
			return fmt.Errorf("saying %s was written: %w", path, printError)
		}
	}
	orphans, orphanedExamplesError := documentation_data.OrphanedExamples(source.root, files)
	if orphanedExamplesError != nil {
		return orphanedExamplesError
	}
	for _, path := range orphans {
		if removeError := os.Remove(filepath.Join(source.root, filepath.FromSlash(path))); removeError != nil {
			return removeError
		}
		if _, printError := fmt.Fprintf(output, "removed %s\n", path); printError != nil {
			return fmt.Errorf("saying %s was removed: %w", path, printError)
		}
	}
	if !recapture {
		if _, printError := fmt.Fprintln(output, notRecaptured); printError != nil {
			return fmt.Errorf("saying the examples were not recaptured: %w", printError)
		}
	}
	unlisted := documentation_data.UnlistedRetirements(inputs)
	for _, name := range unlisted {
		said := documentation_data.UnlistedRetirementMessage(name)
		if _, printError := fmt.Fprintln(output, said); printError != nil {
			return fmt.Errorf("saying %s is gone: %w", name, printError)
		}
	}
	if len(unlisted) > 0 {
		return errorUnlisted
	}
	return nil
}

// staleFiles is a check: every file under source.root that differs from what Build produces, plus every
// example file Build no longer produces. With recapture, the examples are the lint tests' own cases, so a
// committed example that no longer matches its rule's tests is stale; without it, they are the committed
// files, and only what is rendered from them is checked.
func staleFiles(source sources, scratch string, recapture bool) ([]string, error) {
	inputs, gatherError := gather(source, scratch, recapture)
	if gatherError != nil {
		return nil, gatherError
	}
	files, buildError := documentation_data.Build(inputs)
	if buildError != nil {
		return nil, buildError
	}
	return documentation_data.Stale(source.root, files)
}

// gather reads every source Build takes. Without recapture, the examples are the committed files.
func gather(source sources, scratch string, recapture bool) (documentation_data.Inputs, error) {
	inputs, sourceInputsError := documentation_data.SourceInputs(source.root)
	if sourceInputsError != nil {
		return inputs, sourceInputsError
	}
	var helpError error
	if inputs.Help, inputs.VerbHelp, helpError = source.help(scratch); helpError != nil {
		return inputs, helpError
	}
	if !recapture {
		return inputs, nil
	}

	captured := filepath.Join(scratch, "captured")
	if captureError := source.capture(captured); captureError != nil {
		return inputs, captureError
	}
	records, readCapturesError := documentation_data.ReadCaptures(captured)
	if readCapturesError != nil {
		return inputs, readCapturesError
	}
	if len(records) == 0 {
		// A capture that recorded nothing would leave every example orphaned, and a check reading that as a
		// verdict would be checking nothing.
		return inputs, fmt.Errorf("the lint tests ran under capture and recorded no case")
	}
	var withOptions int
	inputs.Examples, withOptions = documentation_data.PickExamples(records)
	_, printError := fmt.Printf(
		"captured %d records; %d distinct cases ran with options, counted for message ids and never shown\n",
		len(records),
		withOptions,
	)
	if printError != nil {
		return inputs, fmt.Errorf("saying what was captured: %w", printError)
	}
	return inputs, nil
}

// captureLintTests runs the lint tests with each asserted case printed to their output (capture.ToOutput), and writes
// the records it read there into directory, one JSON object a line, as ReadCaptures reads them.
//
// No -count=1, as no gate run passes it: Go keys a cached test result on the environment the test reads, and
// capture.ToOutput is the same every run, so a package whose tests didn't change replays its output, its records
// among it, and only the rest rerun (#27bc2tr). -v, since go test prints a passing package's output only then. On a
// failure, everything the tests printed but the records is said, so the failure reads as it would.
func captureLintTests(directory string) error {
	test := exec.Command("go", "test", "-v", capturedPackages)
	test.Env = append(os.Environ(), capture.Variable+"="+capture.ToOutput)
	var output bytes.Buffer
	test.Stdout, test.Stderr = &output, os.Stderr
	runError := test.Run()
	records, rest, readError := capturedOutput(output.Bytes())
	if runError != nil {
		// Ignored: the failure is the tests', and what they said is the most a failed write can lose.
		os.Stderr.Write(rest)
		return fmt.Errorf("the lint tests failed under capture, so their cases are not all asserted: %w", runError)
	}
	if readError != nil {
		return fmt.Errorf("reading the records the lint tests printed: %w", readError)
	}
	if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
		return createDirectoryError
	}
	return os.WriteFile(filepath.Join(directory, "capture-output.jsonl"), records, 0o644)
}

// capturedOutput splits output, what the lint tests printed under capture.ToOutput, into its records, each line's
// JSON after capture.OutputPrefix, one a line, and the rest of what it printed. A line holding the prefix anywhere but
// at its start is no record a write made whole, and fails the read rather than being dropped or read in part.
func capturedOutput(output []byte) ([]byte, []byte, error) {
	// The records, a line each, and every other line the tests printed, kept for a failure to say.
	records := bytes.Buffer{}
	rest := bytes.Buffer{}
	for _, line := range bytes.SplitAfter(output, []byte("\n")) {
		if record, isRecord := bytes.CutPrefix(line, []byte(capture.OutputPrefix)); isRecord {
			records.Write(record)
			continue
		}
		if bytes.Contains(line, []byte(capture.OutputPrefix)) {
			return nil, nil, fmt.Errorf("a record's line was broken by other output: %q", line)
		}
		rest.Write(line)
	}
	return records.Bytes(), rest.Bytes(), nil
}

// binaryHelp builds the cohere binary and returns what its flag sets print: the top level's, and each
// verb's.
func binaryHelp(scratch string) ([]byte, map[string][]byte, error) {
	binary := filepath.Join(scratch, "cohere")
	build := exec.Command("go", "build", "-o", binary, "./command/cohere")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if runError := build.Run(); runError != nil {
		return nil, nil, fmt.Errorf("building ./command/cohere for its help: %w", runError)
	}

	help, helpOutputError := helpOutput(binary, "-help")
	if helpOutputError != nil {
		return nil, nil, helpOutputError
	}
	verbHelp := map[string][]byte{}
	for _, verb := range verbs {
		if verbHelp[verb], helpOutputError = helpOutput(binary, verb, "-help"); helpOutputError != nil {
			return nil, nil, helpOutputError
		}
	}
	return help, verbHelp, nil
}

// helpOutput runs the binary with arguments ending in -help and returns the help it printed, without the
// flag package's `Usage of <path>:` line, which names the temporary binary, or the `cohere: flag: help
// requested` a verb's flag set adds when it returns the request as an error.
func helpOutput(binary string, arguments ...string) ([]byte, error) {
	command := exec.Command(binary, arguments...)
	command.Dir = filepath.Dir(binary)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if runError := command.Run(); runError != nil {
		var exit *exec.ExitError
		if !errors.As(runError, &exit) {
			return nil, runError
		}
	}
	var kept []string
	for _, line := range strings.Split(output.String(), "\n") {
		// The second is the flag package's help error as cohere prints a failure, one sentence
		// (internal/command_line/sentence).
		if strings.HasPrefix(line, "Usage of ") || line == "cohere: "+sentence.FromError(flag.ErrHelp) {
			continue
		}
		kept = append(kept, line)
	}
	return []byte(strings.Join(kept, "\n")), nil
}

// removeScratch removes the temporary directory's files one by one, by name, and then the directories.
func removeScratch(scratch string) {
	var directories []string
	// Ignored: a temporary directory left behind costs disk, never a wrong file.
	_ = filepath.WalkDir(scratch, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil {
			return nil
		}
		if entry.IsDir() {
			directories = append(directories, path)
			return nil
		}
		return os.Remove(path)
	})
	for index := len(directories) - 1; index >= 0; index-- {
		_ = os.Remove(directories[index]) // Ignored: a temporary directory left behind costs disk, never a wrong file.
	}
}
