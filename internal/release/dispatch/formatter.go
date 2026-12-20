package dispatch

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/program_path"
	"github.com/system-inc/cohere/internal/testing/listed_directories"
)

// The formatter's identity: what the format record is keyed by, so it survives a cohere commit that
// leaves the formatter alone.
//
// The record holds the hashes of texts the formatter returned unchanged, and that claim is only as old
// as the printers that made it. Keyed by the whole binary, every cohere commit threw it away, lint-only
// ones included, and the next `s c` reformatted every file. Keyed by this, it is thrown away exactly
// when something that can change what the formatter prints has changed:
//
//   - every Go source the native printers compile from, transitively, which includes the typescript-go
//     parser they parse with, so a compiler pin moving counts;
//   - the pass loop, format.go in internal/driver, in `internal/front_door` in a tree from before that rename
//     (#sbty59e), or in command/cohere in a tree from before the run moved out of the binary's package
//     (FormatterPassLoops, #kvxzwaa), which decides what "formatted" means;
//   - the format phase's check of format-ignore directives, format_ignores.go in internal/driver, and the format
//     record that skips a text the check finds against, format_record.go beside it, which together decide whether
//     a formatted text is recorded at all (FormatterIgnoreCheck, FormatterRecord, #ft27ahs);
//   - the toolchain.
//
// Each file is named by its import path and its own name rather than by where it sits on disk, so a
// committed snapshot, whose compiler is linked in from the extraction cache, and a working tree name
// the same file the same way.

// formatterPackage is the package whose transitive sources decide what the formatter prints.
const formatterPackage = "./internal/format/native"

// FormatterPassLoops are the places the one file outside it that decides what the formatter's output means stands,
// newest first: internal/driver, the run's package once `internal/front_door` is renamed (#sbty59e),
// `internal/front_door`, where the run moved out of the binary's package (#kvxzwaa), and command/cohere, where it was
// before. A launcher is compiled once and builds every commit afresh, so it meets trees from every one of these
// layouts, and names the pass loop by whichever of these the tree holds, keying the identity on which one that was. A
// tree holding none is refused. A launcher built before a path joins this list can't build a tree laid out by it: the
// path lands, and launchers are rebuilt from it, before the move that needs it does.
func FormatterPassLoops() []string {
	return []string{"internal/driver/format.go", "internal/front_door/format.go", "command/cohere/format.go"}
}

// FormatterIgnoreCheck is the format phase's check of format-ignore directives (#ft27ahs): a text it finds a reason
// missing in, or a directive over a node the formatter prints the same, is never recorded as formatted, so an edit to
// it alone changes which texts the record may hold. A tree from before the check holds no such file, and its identity
// is the one it had.
const FormatterIgnoreCheck = "internal/driver/format_ignores.go"

// FormatterRecord is the format record, whose skip of a text the ignore check finds against decides what a record may
// hold, so it belongs in the identity that proves a record as much as the check does: an edit to the skip alone would
// otherwise replay old verdicts (#ft27ahs). It is named only beside the ignore check, so a tree from before the check
// keeps the identity it had.
const FormatterRecord = "internal/driver/format_record.go"

// formatterIgnoreCheckIn is the ignore check's and the format record's inputs in moduleDirectory, and false for a
// tree from before the check.
func formatterIgnoreCheckIn(moduleDirectory string) ([]FormatterInput, bool, error) {
	var inputs []FormatterInput
	for _, name := range []string{FormatterIgnoreCheck, FormatterRecord} {
		sum, fileSumError := fileSum(filepath.Join(moduleDirectory, filepath.FromSlash(name)))
		if name == FormatterIgnoreCheck && errors.Is(fileSumError, os.ErrNotExist) {
			return nil, false, nil
		}
		if fileSumError != nil {
			return nil, false, fileSumError
		}
		inputs = append(inputs, FormatterInput{Name: name, Sum: sum})
	}
	return inputs, true, nil
}

// formatterPassLoopIn is the pass loop's input in moduleDirectory: the first of FormatterPassLoops the tree holds,
// named by that path. It fails when the tree holds none, and on any read error other than a missing file.
func formatterPassLoopIn(moduleDirectory string) (FormatterInput, error) {
	for _, candidate := range FormatterPassLoops() {
		sum, fileSumError := fileSum(filepath.Join(moduleDirectory, filepath.FromSlash(candidate)))
		if errors.Is(fileSumError, os.ErrNotExist) {
			continue
		}
		if fileSumError != nil {
			return FormatterInput{}, fileSumError
		}
		return FormatterInput{Name: candidate, Sum: sum}, nil
	}
	return FormatterInput{}, fmt.Errorf("%s holds no pass loop, none of %s", moduleDirectory,
		strings.Join(FormatterPassLoops(), ", "))
}

// FormatterIdentity hashes the formatter's inputs in moduleDirectory. environment is added to the `go
// list` that finds them, which a snapshot needs to point `GOWORK` at its own workspace.
//
// A module with no formatter package answers empty, and the binary is built unstamped: its format record
// is then keyed by the binary itself, which is always sound and only slower. The package moving is
// caught by TestFormatterInputsCoverWhatCanChangeTheOutput, which needs the real module's list to be
// whole.
func FormatterIdentity(
	runEnvironment []string,
	moduleDirectory string,
	goVersion string,
	environment []string,
) (string, error) {
	if _, statError := os.Stat(
		filepath.Join(moduleDirectory, filepath.FromSlash(formatterPackage)),
	); errors.Is(statError, os.ErrNotExist) {
		return "", nil
	}
	inputs, formatterInputsError := FormatterInputs(runEnvironment, moduleDirectory, environment)
	if formatterInputsError != nil {
		return "", formatterInputsError
	}
	return hashFormatterInputs(goVersion, inputs), nil
}

// FormatterInput is one file the formatter is built from: its name by import path, and its content's
// SHA-256.
type FormatterInput struct {
	Name string
	Sum  string
}

// FormatterInputs lists every file the formatter is built from.
func FormatterInputs(runEnvironment []string, moduleDirectory string, environment []string) ([]FormatterInput, error) {
	const template = `{{if not .Standard}}{{$package := .ImportPath}}{{$directory := .Dir}}` +
		`{{range .GoFiles}}{{$package}}{{"\t"}}{{$directory}}{{"\t"}}{{.}}{{"\n"}}{{end}}` +
		`{{range .EmbedFiles}}{{$package}}{{"\t"}}{{$directory}}{{"\t"}}{{.}}{{"\n"}}{{end}}` +
		`{{range .IgnoredGoFiles}}{{$package}}{{"\t"}}{{$directory}}{{"\t"}}{{.}}{{"\tignored\n"}}{{end}}` +
		`{{end}}`
	listEnvironment := environmentIn(moduleDirectory, slices.Concat(baseEnvironment(runEnvironment), environment))
	goPath, lookGoError := program_path.InEnvironment(listEnvironment, "go")
	if lookGoError != nil {
		return nil, fmt.Errorf("listing the formatter's inputs: %w", lookGoError)
	}
	// go changes into the module itself with -C, its first argument, and the command's Dir stays unset: starting a
	// child in a directory stats that directory in this process, and the test cache keys a stat of the module root on
	// its time, so a test of the inputs would rerun on any entry added at the root.
	command := exec.Command(goPath, "-C", moduleDirectory, "list", "-deps", "-f", template, formatterPackage)
	command.Env = listEnvironment
	output, outputError := command.Output()
	if outputError != nil {
		var exitError *exec.ExitError
		if errors.As(outputError, &exitError) {
			return nil, fmt.Errorf("listing the formatter's inputs: %w\n%s", outputError, exitError.Stderr)
		}
		return nil, fmt.Errorf("listing the formatter's inputs: %w", outputError)
	}

	inputs := []FormatterInput{}
	// Each listed package's place in listed, by directory.
	listedDirectories := map[string]int{}
	var listed []listed_directories.Package
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 && (len(fields) != 4 || fields[3] != "ignored") {
			continue
		}
		index, isListed := listedDirectories[fields[1]]
		if !isListed {
			index = len(listed)
			listedDirectories[fields[1]] = index
			listed = append(listed, listed_directories.Package{ImportPath: fields[0], Directory: fields[1]})
		}
		if len(fields) == 4 {
			// A file the constraints leave out is no input, but an edit in place that flips it in makes one, so the
			// test of the inputs is keyed on it; a test file never is one, whichever way it reads (#pp8rm6e).
			listed[index].IgnoredFiles = append(listed[index].IgnoredFiles,
				listed_directories.WithoutTestFiles([]string{fields[2]})...)
			continue
		}
		sum, fileSumError := fileSum(filepath.Join(fields[1], fields[2]))
		if fileSumError != nil {
			return nil, fileSumError
		}
		inputs = append(inputs, FormatterInput{Name: fields[0] + "/" + filepath.ToSlash(fields[2]), Sum: sum})
	}
	// What go list read, read again in this process, so a test of the inputs has its result keyed on a file added to
	// a formatter package, or flipped in by its constraints (#cmpsz8p).
	listed_directories.Open(moduleDirectory, []string{formatterPackage}, listed)
	// The printers alone are dozens of files, so a short list is a `go list` that answered about
	// something else, and an identity hashed from it would match a formatter it does not describe.
	if len(inputs) < 10 {
		return nil, fmt.Errorf(
			"go list found %d formatter inputs in %s, which cannot be right",
			len(inputs),
			moduleDirectory,
		)
	}

	passLoop, passLoopError := formatterPassLoopIn(moduleDirectory)
	if passLoopError != nil {
		return nil, passLoopError
	}
	inputs = append(inputs, passLoop)
	ignoreCheck, holdsIgnoreCheck, ignoreCheckError := formatterIgnoreCheckIn(moduleDirectory)
	if ignoreCheckError != nil {
		return nil, ignoreCheckError
	}
	if holdsIgnoreCheck {
		inputs = append(inputs, ignoreCheck...)
	}
	return inputs, nil
}

// hashFormatterInputs is the identity of a set of inputs under a toolchain, whatever order they came in.
func hashFormatterInputs(goVersion string, inputs []FormatterInput) string {
	lines := make([]string, 0, len(inputs))
	for _, input := range inputs {
		lines = append(lines, input.Name+"\x00"+input.Sum)
	}
	sort.Strings(lines)
	digest := sha256.New()
	fmt.Fprintf(digest, "formatter\x00%s\x00", goVersion)
	for _, line := range lines {
		fmt.Fprintf(digest, "%s\x00", line)
	}
	return hex.EncodeToString(digest.Sum(nil))[:hashLength]
}

// fileSum is a file's sha256 in lowercase hex, for a formatter input and for a shared cohere-swift alike
// (swift_shared.go).
func fileSum(path string) (string, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return "", fmt.Errorf("reading %s to checksum it: %w", path, readError)
	}
	sum := sha256.Sum256(contents)
	return hex.EncodeToString(sum[:]), nil
}
