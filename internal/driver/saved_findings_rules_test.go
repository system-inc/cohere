//go:build cohere_rules

package driver

import (
	"errors"
	"io/fs"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// givenBoolean and givenUnknown are a function takenGiven compares the answer of to true. The comparison says nothing
// new of a boolean, so no-unnecessary-boolean-literal-compare takes it out, and it is needed of an unknown. What the
// rule says of takenGiven's file therefore turns on the other file alone.
const (
	givenBoolean    = "export function given(): boolean {\n    return true;\n}\n"
	givenUnknown    = "export function given(): unknown {\n    return true;\n}\n"
	takenGiven      = "import { given } from './Given';\n\nexport const taken = given() === true;\n"
	takenGivenFixed = "import { given } from './Given';\n\nexport const taken = given();\n"
)

// stops is a file no-debugger fixes, a rule that reads nothing but the file, so what is on record of it rests on the
// file's bytes alone.
const (
	stops      = "export function stop(): number {\n    debugger;\n    return 1;\n}\n"
	stopsFixed = "export function stop(): number {\n    return 1;\n}\n"
)

// plainLazy and lazyLazy are a class whose width is its own property, and one whose width is an accessor, which
// copiedLazy's spread leaves behind. The copy rule reads every file to say so, and keeps what it read of each.
const (
	plainLazy  = "export class Lazy {\n    width = 1;\n}\n"
	lazyLazy   = "export class Lazy {\n    get width(): number {\n        return 1;\n    }\n}\n"
	copiedLazy = "import { Lazy } from './Lazy';\n\nexport interface StyleInterface {\n    width: number;\n}\n" +
		"const held: StyleInterface = new Lazy();\nexport const copied = { ...held };\n"
)

// savedFindingsRules are the settings of the projects below, as Cohere.ts holds them.
const savedFindingsRules = `{"rules":{"no-debugger":"error","prefer-const":"error","prefer-object-has-own":"error",` +
	`"@typescript-eslint/method-signature-style":"error",` +
	`"@typescript-eslint/no-unnecessary-boolean-literal-compare":"error",` +
	`"adamic/no-prototype-member-copy":"error"}}`

// A run that only fixes replays the findings other runs recorded, and does exactly what it does with no cache at all
// (#edj1s2m): the same words, the same exit and the same bytes in every file. The cache is filled by a plain run and by
// one that writes nothing, over the project as it is and over an older version of it, whose recorded answers no longer
// hold where the edit since reaches. It records none, nor what a rule kept of each file, so what it reads is there
// unchanged for the next run.
func TestARunThatOnlyFixesDoesWhatItDoesWithNoCache(test *testing.T) {
	test.Parallel()
	const others = 8
	sound := map[string]string{
		"Counter.ts": guardedCounter, "Owns.ts": guardedOwnsFormatted, "Given.ts": givenBoolean, "Taken.ts": takenGiven,
	}
	outside := map[string]string{
		"Handler.ts":        guardedHandler,
		"outside/Caller.ts": strings.Replace(guardedCallerFixed, "./Handler", "../Handler", 1),
		"Use.ts":            "import { handler } from './outside/Caller';\n\nexport const used = handler;\n",
	}
	for _, testCase := range []struct {
		name string
		// files is the project as the run finds it, and older what some of its files held when the cache was filled.
		files map[string]string
		older map[string]string
		// want is each file the run changes, as it leaves it.
		want map[string]string
		// keepsParts is whether the copy rule has something to keep of the files.
		keepsParts bool
		// held is how many findings say they weren't fixed, which make the run exit 1.
		held int
	}{
		{name: "sound fixes and a held one", files: sound,
			want: map[string]string{"Counter.ts": guardedCounterFixed, "Taken.ts": takenGivenFixed}, held: 1},
		{name: "an older version where nothing needed fixing", files: sound,
			older: map[string]string{"Counter.ts": guardedCounterFixed, "Owns.ts": "export const owns = 1;\n",
				"Taken.ts": "export const taken = 1;\n"},
			want: map[string]string{"Counter.ts": guardedCounterFixed, "Taken.ts": takenGivenFixed}, held: 1},
		{name: "an edit to the file itself that makes a fix due", files: map[string]string{"Stops.ts": stops},
			older: map[string]string{"Stops.ts": stopsFixed}, want: map[string]string{"Stops.ts": stopsFixed}},
		{name: "an edit elsewhere that makes a fix due", files: sound,
			older: map[string]string{"Given.ts": givenUnknown},
			want:  map[string]string{"Counter.ts": guardedCounterFixed, "Taken.ts": takenGivenFixed}, held: 1},
		{name: "an edit elsewhere that makes a recorded fix wrong",
			files: map[string]string{"Given.ts": givenUnknown, "Taken.ts": takenGiven},
			older: map[string]string{"Given.ts": givenBoolean}},
		{name: "an edit that moves what the copy rule kept",
			files: map[string]string{"Counter.ts": guardedCounter, "Lazy.ts": lazyLazy, "Copied.ts": copiedLazy},
			older: map[string]string{"Lazy.ts": plainLazy}, want: map[string]string{"Counter.ts": guardedCounterFixed},
			keepsParts: true},
		{name: "a fix that breaks a file the tsconfig doesn't name", files: outside, held: 1},
		{name: "nothing to fix", files: map[string]string{"Given.ts": givenBoolean, "Taken.ts": takenGivenFixed}},
	} {
		for _, filling := range [][]string{nil, {"--no-fix"}} {
			for _, arguments := range [][]string{{"--fix"}, {"--fix", "--types"}} {
				name := strings.Join(slices.Concat([]string{testCase.name + ": cohere"}, filling, []string{"then"},
					arguments), " ")
				test.Run(name, func(test *testing.T) {
					test.Parallel()
					files := map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(savedFindingsRules)}
					for index := range others {
						files["Other"+strconv.Itoa(index)+".ts"] = "export const other = " + strconv.Itoa(index) + ";\n"
					}
					maps.Copy(files, testCase.files)
					root := writeGuardedProject(test, files)
					// The filling run formats the settings files, whose bytes findings are recorded under, so it goes
					// first and they are kept as it leaves them.
					runInProcess(test, root, nil)
					writeTree(test, root, testCase.files)
					writeTree(test, root, testCase.older)
					filled, _ := runInProcess(test, root, nil, slices.Concat(filling, []string{"--verbose"})...)
					// Whatever that run wrote is taken back, and the project is what it is now.
					writeTree(test, root, testCase.files)
					found := treeForTest(test, root)

					recorded := findingsOnRecord(test, root)
					if recorded["findings.gob"] == "" || testCase.keepsParts && recorded["parts.gob"] == "" {
						test.Fatalf("the cache holds no findings, so nothing is replayed:\n%s", filled)
					}
					cached, cachedExit := runInProcess(test, root, nil, arguments...)
					cachedTree := treeForTest(test, root)
					if now := findingsOnRecord(test, root); !maps.Equal(now, recorded) {
						test.Errorf("a run that only fixes changed the record: it held %q and holds %q, of other bytes",
							slices.Sorted(maps.Keys(recorded)), slices.Sorted(maps.Keys(now)))
					}
					writeTree(test, root, found)
					cold, coldExit := runInProcess(test, root, nil, slices.Concat(arguments, []string{"--no-cache"})...)
					coldTree := treeForTest(test, root)

					want := maps.Clone(found)
					maps.Copy(want, testCase.want)
					if !maps.Equal(cachedTree, want) {
						test.Errorf("the cached run left %v\nwant %v", changedBetween(want, cachedTree),
							changedBetween(cachedTree, want))
					}
					if !maps.Equal(coldTree, want) {
						test.Errorf("the run with no cache left %v\nwant %v", changedBetween(want, coldTree),
							changedBetween(coldTree, want))
					}
					wantExit := 0
					if testCase.held > 0 {
						wantExit = 1
					}
					if cachedExit != wantExit || coldExit != wantExit {
						test.Errorf("exit %d cached and %d with no cache, want %d", cachedExit, coldExit, wantExit)
					}
					if held := strings.Count(cached, "· not fixed: "); held != testCase.held {
						test.Errorf("%d findings say they weren't fixed, want %d", held, testCase.held)
					}
					if timeless(cached) != timeless(cold) {
						test.Error("the two runs don't say the same")
					}

					// The findings are still there, so the same run again says how many it replayed.
					writeTree(test, root, found)
					verbose, _ := runInProcess(test, root, nil, slices.Concat(arguments, []string{"--verbose"})...)
					if replayed := findingsReplayed(test, verbose); replayed < others {
						test.Errorf("%d files' findings were replayed, want the %d nothing touched at least",
							replayed, others)
					}
					if test.Failed() {
						test.Logf("cached:\n%s\nwith no cache:\n%s\nverbose:\n%s", cached, cold, verbose)
					}
				})
			}
		}
	}
}

// A rule that crashed on a file left no finding on record for it, so a run that only fixes asks the rule again, names
// the crash and exits 1, as it does with no cache, and one that crashes on what a replayed finding's fix leaves is
// named too.
func TestARunThatOnlyFixesNamesACrashOverSavedFindings(test *testing.T) {
	test.Parallel()
	const planted = "cohere-test/panics-on-marked-file"
	const fixable = "export function check(flag: boolean): boolean {\n    debugger;\n    return !flag;\n}\n"
	binary := buildPlantedPanicCohere(test)
	for _, marker := range []string{"cohere-test: panic here", "cohere-test: panic once fixed"} {
		for _, arguments := range [][]string{{"--fix"}, {"--fix", "--types"}} {
			test.Run(marker+" "+strings.Join(arguments, " "), func(test *testing.T) {
				test.Parallel()
				run := func(root string, arguments ...string) (string, int) {
					test.Helper()
					command := exec.Command(binary, append([]string{"--json", "--no-format"}, arguments...)...)
					command.Dir = root
					combined, runError := command.CombinedOutput()
					var exitError *exec.ExitError
					if runError != nil && !errors.As(runError, &exitError) {
						test.Fatal(runError)
					}
					if exitError == nil {
						return string(combined), 0
					}
					return string(combined), childExitCode(test, exitError)
				}
				files := map[string]string{
					"crashes.ts": "// " + marker + "\n" + fixable, "survives.ts": fixable,
					"Cohere.ts": settings_fixture.CohereTypeScript(
						`{"rules":{"` + planted + `":"error","no-debugger":"error"}}`),
				}
				root := writeGuardedProject(test, files)
				run(root, "--no-fix")
				if findingsOnRecord(test, root)["findings.gob"] == "" {
					test.Fatal("the cache holds no findings, so nothing is replayed")
				}
				found := treeForTest(test, root)
				cached, cachedExit := run(root, arguments...)
				cachedTree := treeForTest(test, root)
				writeTree(test, root, found)
				cold, coldExit := run(root, slices.Concat(arguments, []string{"--no-cache"})...)
				coldTree := treeForTest(test, root)

				requireOneCrashInJson(test, cached, planted, filepath.Join(root, "crashes.ts"))
				requireOneCrashInJson(test, cold, planted, filepath.Join(root, "crashes.ts"))
				if cachedExit != 1 || coldExit != 1 {
					test.Errorf("exit %d cached and %d with no cache, want 1", cachedExit, coldExit)
				}
				if !maps.Equal(cachedTree, coldTree) {
					test.Errorf("the cached run left %v\nand the one with no cache %v",
						changedBetween(coldTree, cachedTree), changedBetween(cachedTree, coldTree))
				}
				if strings.Contains(cachedTree["survives.ts"], "debugger") {
					test.Error("the other file's fix wasn't written")
				}
				if test.Failed() {
					test.Logf("cached:\n%s\nwith no cache:\n%s", cached, cold)
				}
			})
		}
	}
}

// treeForTest is the text of every file under root but the caches, by its slash-separated path from it.
func treeForTest(test *testing.T, root string) map[string]string {
	test.Helper()
	tree := map[string]string{}
	if walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		if entry.IsDir() {
			if entry.Name() == ".cache" {
				return filepath.SkipDir
			}
			return nil
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		tree[filepath.ToSlash(relative)] = readForTest(test, path)
		return nil
	}); walkError != nil {
		test.Fatal(walkError)
	}
	return tree
}

// changedBetween is each file of after that before doesn't hold as it is.
func changedBetween(before map[string]string, after map[string]string) map[string]string {
	changed := map[string]string{}
	for name, text := range after {
		if was, held := before[name]; !held || was != text {
			changed[name] = text
		}
	}
	return changed
}

// findingsOnRecord is the bytes of every file the project at root keeps findings in, and what rules kept beside them,
// by its name.
func findingsOnRecord(test *testing.T, root string) map[string]string {
	test.Helper()
	record := map[string]string{}
	for _, pattern := range []string{"findings.gob", "parts.gob", "parts-*.pack"} {
		paths, globError := filepath.Glob(filepath.Join(cache_directory.For(root, "."), pattern))
		if globError != nil {
			test.Fatal(globError)
		}
		for _, path := range paths {
			record[filepath.Base(path)] = readForTest(test, path)
		}
	}
	return record
}

// runDurations is each length of time a run prints.
var runDurations = regexp.MustCompile(`\d+(\.\d+)?(ms|s|µs)\b`)

// timeless is output with every length of time in it alike.
func timeless(output string) string {
	return runDurations.ReplaceAllString(output, "T")
}

// findingsReplayed is how many files' findings a verbose run that only fixes says it took from the cache, none when it
// says nothing of them.
func findingsReplayed(test *testing.T, output string) int {
	test.Helper()
	said := regexp.MustCompile(`(?m)^fix: (\d+) of \d+ files replayed from cache`).FindStringSubmatch(output)
	if said == nil {
		return 0
	}
	count, countError := strconv.Atoi(said[1])
	if countError != nil {
		test.Fatal(countError)
	}
	return count
}
