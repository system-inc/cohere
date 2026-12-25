package load

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// countedCacheEnvironment is environment with `GOCACHEPROG` naming a cache program of the test's own, and how many
// times go has started it: chattyCacheProgram, but that it writes a line to a file as it starts in place of saying one.
func countedCacheEnvironment(test *testing.T, environment []string) ([]string, func() int) {
	test.Helper()
	directory := test.TempDir()
	log, program := filepath.Join(directory, "started"), filepath.Join(directory, "counted-cache")
	contents := strings.Replace(chattyCacheProgram, "echo '"+chattySaying+"' >&2\n", "echo started >> '"+log+"'\n", 1)
	if contents == chattyCacheProgram {
		test.Fatal("the cache program says no line to count its starts by")
	}
	if writeError := executable_testing.WriteFile(program, []byte(contents), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	starts := func() int {
		test.Helper()
		started, readError := os.ReadFile(log)
		if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
			test.Fatal(readError)
		}
		return strings.Count(string(started), "\n")
	}
	return append(slices.Clone(environment), "GOCACHEPROG="+program), starts
}

// Reading the go environment starts no cache program, and its answer is the one go gives through the program and with
// none (#b4esgzx), for the host's build and for others. The same go env run under the program as the person's go would
// run it starts it, so a run would wait for it at every build it checks.
func TestReadingTheGoEnvironmentStartsNoCacheProgram(test *testing.T) {
	test.Parallel()

	for name, build := range map[string][]string{
		"the host's build":        nil,
		"another system's build":  {"GOOS=linux", "GOARCH=arm64"},
		"a build with cgo on":     {"CGO_ENABLED=1"},
		"a build with C flags":    {"CGO_CFLAGS=-O1 -DNAMED=1", "CGO_LDFLAGS=-lm"},
		"a build with a compiler": {"CC=cc -pipe"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			workspace, environment := writeSharedBuildList(test, sharedBuildListFiles)
			environment = append(environment, build...)
			through, starts := countedCacheEnvironment(test, environment)
			command := exec.Command("go", append([]string{"env", "-json"}, goEnvironmentNames...)...)
			command.Dir = build_inputs.OutsideModule(test, workspace)
			command.Env = append(append(os.Environ(), through...), "PWD="+workspace)
			output, runError := command.Output()
			if runError != nil {
				test.Fatal(runError)
			}
			persons := map[string]string{}
			if decodeError := json.Unmarshal(output, &persons); decodeError != nil {
				test.Fatal(decodeError)
			}
			before := starts()
			if before == 0 {
				test.Fatal("go env under the cache program never started it, so this proves nothing")
			}
			answered := goEnvironmentOf(test, workspace, through)
			if started := starts() - before; started != 0 {
				test.Errorf("reading the go environment started the cache program %d times", started)
			}
			if !maps.Equal(answered.answer, persons) {
				test.Errorf("the go environment is read as\n%v\nwant what go answers through the program,\n%v",
					answered.answer, persons)
			}
			if without := goEnvironmentOf(test, workspace, environment); !maps.Equal(answered.answer, without.answer) {
				test.Errorf("the go environment is read as\n%v\nwant what go answers with no program,\n%v",
					answered.answer, without.answer)
			}
		})
	}
}

// The two variables go env could answer otherwise with no cache program are asked by nobody (#b4esgzx): the program's
// own name, and the C compiler's flags, which go looks up in the build cache. A reader that came to need either would
// read an answer that isn't the person's.
func TestNobodyAsksWhatTheCacheProgramCouldMove(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"GOCACHEPROG", "GOGCCFLAGS"} {
		if slices.Contains(goEnvironmentNames, name) {
			test.Errorf("go env is asked for %s, which runGoEnvironment answers with no cache program", name)
		}
	}
}

// go still translates cgo through the person's cache program (#b4esgzx): the commands after go env run under the
// environment as it was given.
func TestTheCgoTranslationStillStartsTheCacheProgram(test *testing.T) {
	test.Parallel()
	cgo_testing.RequireTranslation(test)

	directory := test.TempDir()
	writeListingFiles(test, directory, translationFiles)
	through, starts := countedCacheEnvironment(test, translationEnvironment)
	goEnvironment := goEnvironmentOf(test, directory, through)
	listed, listError := list(goEnvironment, []string{"./..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	before := starts()
	// Ignored: the program keeps nothing, so what go makes of it is go's to say. That go asked it is what's held.
	_, _ = listCompiled(goEnvironment.guard, directory, translatedEnvironment(goEnvironment), listed)
	if starts() == before {
		test.Error("go list -compiled never started the cache program the environment names")
	}
}
