//go:build cohere_rules

package driver

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The guard answers alike with a cache and without one about a file the project imports and its tsconfig doesn't name
// (#8s9nd5f). A check that replays the cache asks only the files the tsconfig names, and a whole one asks every file of
// the program. Which of the two each side of the guard's comparison is turns on how many files moved since the cache
// was filled, so a fix that broke such a file could be written, and an error that stood in one be taken for a fix's.
//
// So each project is run after every kind of run that can fill the cache, by every kind that can read it, with few of
// its files fixed and with most, and with the cache filled when the fixed files held what the fixes make of them. One
// project is filled for all the runs that follow it, and each starts from a copy.
func TestTheGuardAnswersAlikeForAFileOutsideTheProject(test *testing.T) {
	test.Parallel()
	const tsconfig = `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","skipLibCheck":false,"lib":["ES2021"],"types":[]},"include":["src/*.ts"]}`
	const others = 8
	const unsaid = -1
	otherFiles := func(text string) map[string]string {
		files := map[string]string{}
		for index := range others {
			files["src/Other"+strconv.Itoa(index)+".ts"] = text
		}
		return files
	}
	broken := map[string]string{
		"src/Handler.ts":    guardedHandler,
		"outside/Caller.ts": strings.Replace(guardedCallerFixed, "./Handler", "../src/Handler", 1),
		"src/Use.ts":        "import { handler } from '../outside/Caller';\n\nexport const used = handler;\n",
	}
	brokenGlobally := map[string]string{
		"src/Handler.ts":    strings.TrimPrefix(guardedHandler, "export "),
		"outside/Caller.ts": guardedCallerBodyFixed,
		"src/Use.ts":        broken["src/Use.ts"],
	}
	besideHalf := func(files map[string]string) map[string]string {
		both := map[string]string{"src/Half.ts": "export const half: number = ;\n"}
		maps.Copy(both, files)
		return both
	}
	standing := map[string]string{
		"src/One.ts": "export class One {\n    weight = 1;\n}\n",
		"outside/Extra.ts": "import { One } from '../src/One';\n\nexport class Extra extends One {\n" +
			"    get weight(): number {\n        return 2;\n    }\n}\n",
		"src/Use.ts": "import { Extra } from '../outside/Extra';\n\nexport const extra = new Extra();\n",
	}
	standingInstalled := map[string]string{
		"node_modules/installed/package.json": `{"name":"installed","version":"1.0.0","types":"index.d.ts"}`,
		"node_modules/installed/index.d.ts":   "export declare const installed: MissingInterface;\n",
		"src/Use.ts":                          "import { installed } from 'installed';\n\nexport { installed };\n",
	}
	for _, testCase := range []struct {
		name  string
		files map[string]string
		// filled is what each of the project's other files holds when the cache is filled, and others what it holds
		// after, which prefer-const fixes or nothing does.
		filled string
		others string
		// held is how many findings say they weren't fixed, or unsaid in a project whose runs stop before they say.
		held int
	}{
		{"a fix that breaks it, few files fixed", broken, guardedCounterFixed, guardedCounterFixed, 1},
		{"a fix that breaks it, most files fixed", broken, guardedCounter, guardedCounter, 1},
		{"a fix that breaks it, most files fixed before", broken, guardedCounterFixed, guardedCounter, 1},
		{"a fix that breaks it through a global", brokenGlobally, guardedCounterFixed, guardedCounterFixed, 1},
		{"a fix that breaks it beside a file that doesn't parse", besideHalf(broken), guardedCounterFixed,
			guardedCounterFixed, unsaid},
		{"a fix that breaks it through a global beside a file that doesn't parse", besideHalf(brokenGlobally),
			guardedCounterFixed, guardedCounterFixed, unsaid},
		{"an error that stood in it, most files fixed", standing, guardedCounter, guardedCounter, 0},
		{"an error that stood in it, most files fixed before", standing, guardedCounterFixed, guardedCounter, 0},
		{"an error that stood in an installed file", standingInstalled, guardedCounter, guardedCounter, 0},
	} {
		for _, filling := range [][]string{nil, {"--fix"}, {"--no-fix"}} {
			name := strings.Join(append([]string{testCase.name + ": cohere"}, filling...), " ")
			test.Run(name, func(test *testing.T) {
				test.Parallel()
				files := otherFiles(testCase.filled)
				files["tsconfig.json"] = tsconfig
				maps.Copy(files, testCase.files)
				filled := writeGuardedProject(test, files)
				runInProcess(test, filled, nil, filling...)
				// Whatever that run wrote is taken back, and one more file moves, so the run after is not a replay.
				writeTree(test, filled, testCase.files)
				writeTree(test, filled, otherFiles(testCase.others))
				writeTree(test, filled, map[string]string{
					"src/Use.ts": testCase.files["src/Use.ts"] + "export const more = 1;\n",
				})

				runs := [][]string{nil, {"--fix"}, {"--fix", "--types"}, {"--no-fix"}}
				// A run with no cache reads nothing the filling left there, so it is asked after one filling alone: the
				// plain one, which also formats the settings files and so leaves the most outside the cache.
				if filling == nil {
					runs = append(runs, []string{"--no-cache"}, []string{"--no-fix", "--no-cache"})
				}
				for _, arguments := range runs {
					test.Run(strings.Join(append([]string{"then"}, arguments...), " "), func(test *testing.T) {
						test.Parallel()
						// Each run starts from the project as it was filled, whose cache a copy keeps.
						root := filepath.Join(realPathIn(test, test.TempDir(), "."), "copied")
						copyTree(test, filled, root)

						verbose := slices.Concat(arguments, []string{"--verbose"})
						output, code := runInProcess(test, root, nil, verbose...)
						// A copy that lost its cache would make each of these a run with none. A run that writes
						// nothing, after one that wrote nothing, says what it replayed, wherever the project parses.
						wroteNothing := slices.Contains(filling, "--no-fix") && testCase.filled == testCase.others
						if wroteNothing && slices.Equal(arguments, filling) && testCase.held != unsaid &&
							!strings.Contains(output, "replayed from cache") {
							test.Error("the run replayed nothing, so its copy of the project lost the cache")
						}
						// A fix held is something still wrong. A run that wrote one unseen could exit 0 over it.
						if testCase.held != 0 && code != 1 {
							test.Errorf("the run exited %d with a fix held, want 1", code)
						}
						held := strings.Count(output, "· not fixed: ")
						if testCase.held != unsaid && held != testCase.held {
							test.Errorf("%d findings say they weren't fixed, want %d", held, testCase.held)
						}
						// An error that stood is asked of the program before the fixes, with no search for its cause.
						if testCase.held == 0 && strings.Contains(output, " trial") {
							test.Error("the guard searched for the cause of an error that stood")
						}
						for name, text := range testCase.files {
							if name == "src/Use.ts" {
								continue
							}
							if got := readForTest(test, filepath.Join(root, name)); got != text {
								test.Errorf("%s holds:\n%s\nwant it as it was", name, got)
							}
						}
						want := guardedCounterFixed
						if slices.Contains(arguments, "--no-fix") {
							want = testCase.others
						}
						for name := range otherFiles("") {
							if got := readForTest(test, filepath.Join(root, name)); got != want {
								test.Errorf("%s holds:\n%s\nwant:\n%s", name, got, want)
							}
						}
						if test.Failed() {
							test.Log(output)
						}
					})
				}
			})
		}
	}
}
