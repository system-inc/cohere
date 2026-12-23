//go:build cohere_rules

package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// guardedCounter is a file prefer-const fixes and the formatter tidies, and nothing breaks.
const (
	guardedCounter      = "let   counter = 1;\nexport const count = counter;\n"
	guardedCounterFixed = "const counter = 1;\nexport const count = counter;\n"
)

// guardedOwns is a file prefer-object-has-own fixes to Object.hasOwn, which the project's ES2021 lib doesn't declare,
// and prefer-const fixes soundly. guardedOwnsFormatted is the file with its formatting alone.
const (
	guardedOwns = "export function owns(value: object, key: string): boolean {\n" +
		"    return   Object.prototype.hasOwnProperty.call(value, key);\n}\n"
	guardedOwnsFormatted = "export function owns(value: object, key: string): boolean {\n" +
		"    return Object.prototype.hasOwnProperty.call(value, key);\n}\n"
)

// guardedHandler is an interface method-signature-style turns into a property, which TypeScript compares strictly, so
// a caller that took a narrower argument stops fitting. guardedCaller is that caller, in a file of its own that
// prefer-const fixes soundly.
const (
	guardedHandler    = "export interface HandlerInterface {\n    handle(value: string | number): void;\n}\n"
	guardedCallerBody = "let words = ['one'];\nexport const handler: HandlerInterface = {\n" +
		"    handle: function(value: string) {\n        words.push(value);\n    },\n};\n"
	guardedCallerBodyFixed = "const words = ['one'];\nexport const handler: HandlerInterface = {\n" +
		"    handle: function(value: string) {\n        words.push(value);\n    },\n};\n"
	guardedCaller      = "import type { HandlerInterface } from './Handler';\n\n" + guardedCallerBody
	guardedCallerFixed = "import type { HandlerInterface } from './Handler';\n\n" + guardedCallerBodyFixed
)

// guardedWord is an interface and a word whose fixes leave an error only together. method-signature-style has the
// interface's member compared strictly, and prefer-const narrows the word's type to the one word it is, which
// guardedTaker's member then takes where the interface's takes any. With either fix alone it fits.
const (
	guardedWordInterface = "export interface WordInterface {\n    take(value: string): void;\n}\n"
	guardedWord          = "let word = 'one';\nexport type WordType = typeof word;\n"
	guardedTaker         = "const words = ['one'];\nexport const taker: WordInterface = {\n" +
		"    take: function(value: WordType) {\n        words.push(value);\n    },\n};\n"
)

// writeGuardedProject writes files as a project the guard's tests run in, its rules the three the fixtures need.
func writeGuardedProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := realPathIn(test, test.TempDir(), ".")
	project := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","lib":["ES2021"],"types":[]},"include":["*.ts"],"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error",` +
			`"prefer-object-has-own":"error","@typescript-eslint/method-signature-style":"error"}}`),
	}
	for name, text := range files {
		project[name] = text
	}
	writeTree(test, root, project)
	return root
}

// A fix that would leave a type error is never written, and every sound one is, in each way a run fixes: a plain run
// and `--fix` leave the same files, each held file formatted and its finding saying why, and `--no-fix` names exactly
// the files they change and says the same (#a29cv84). No run leaves a type error the project didn't have.
func TestAFixThatWouldLeaveATypeErrorIsHeld(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name  string
		files map[string]string
		// fixed is what a writing run leaves in each file it changes.
		fixed map[string]string
		// said is what the held findings say.
		said []string
		// held is how many repairs are held.
		held int
		// broken is the type errors the project starts with, and ends with.
		broken []string
	}{
		{
			name:  "in the file it fixes",
			files: map[string]string{"Owns.ts": guardedOwns, "Counter.ts": guardedCounter},
			fixed: map[string]string{"Owns.ts": guardedOwnsFormatted, "Counter.ts": guardedCounterFixed},
			said: []string{
				"prefer-object-has-own",
				"not fixed: the rewrite leaves TS2550: Property 'hasOwn' does not exist on type 'ObjectConstructor'",
			},
			held: 1,
		},
		{
			name:  "in a file another rule fixes too, whose fix lands",
			files: map[string]string{"Both.ts": "let one = 1;\nexport const two = one;\n" + guardedOwns},
			fixed: map[string]string{"Both.ts": "const one = 1;\nexport const two = one;\n" + guardedOwnsFormatted},
			said:  []string{"prefer-object-has-own", "not fixed: the rewrite leaves TS2550"},
			held:  1,
		},
		{
			name: "more than once in the file it fixes",
			files: map[string]string{
				"Twice.ts":   guardedOwnsFormatted + strings.Replace(guardedOwnsFormatted, "owns", "ownsToo", 1),
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  []string{"not fixed: the rewrite leaves TS2550", "and 1 more type error"},
			held:  2,
		},
		{
			name: "in a file, and in one it imports for a reason of that one's own",
			files: map[string]string{
				"Handler.ts": guardedHandler + guardedOwnsFormatted, "Caller.ts": guardedCaller,
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Caller.ts": guardedCallerFixed, "Counter.ts": guardedCounterFixed},
			said: []string{
				"not fixed: the rewrite leaves TS2550", "not fixed: the rewrite leaves TS2322", "in Caller.ts",
			},
			held: 2,
		},
		{
			name: "in a file, and in one whose global it uses for a reason of that one's own",
			files: map[string]string{
				"Handler.ts": strings.TrimPrefix(guardedHandler, "export ") +
					strings.TrimPrefix(guardedOwnsFormatted, "export "),
				"Caller.ts": guardedCallerBody, "Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Caller.ts": guardedCallerBodyFixed, "Counter.ts": guardedCounterFixed},
			said: []string{
				"not fixed: the rewrite leaves TS2550", "not fixed: the rewrite leaves TS2322", "in Caller.ts",
			},
			held: 2,
		},
		{
			name: "from its own fix and an import's, each on its own and in the same words, with nothing else fixed",
			files: map[string]string{
				"Handler.ts": guardedHandler,
				"Caller.ts": guardedCallerFixed + strings.Replace(guardedHandler, "Handler", "OwnHandler", 1) +
					strings.ReplaceAll(strings.TrimPrefix(guardedCallerBodyFixed, "const words = ['one'];\n"),
						"andler: H", "andlerToo: OwnH"),
			},
			said: []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held: 2,
		},
		{
			name: "beside a dead directive, whose removal lands",
			files: map[string]string{
				"Dead.ts": "// eslint-disable-next-line no-debugger -- there was one\nexport const dead = 1;\n" +
					guardedOwnsFormatted,
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{
				"Dead.ts": "export const dead = 1;\n" + guardedOwnsFormatted, "Counter.ts": guardedCounterFixed,
			},
			said: []string{"prefer-object-has-own", "not fixed: the rewrite leaves TS2550"},
			held: 1,
		},
		{
			name: "from two rules in one file, each on its own",
			files: map[string]string{
				"Each.ts": "let one = 1;\nexport const two = one;\n" + guardedOwnsFormatted + guardedHandler +
					strings.TrimPrefix(guardedCallerBodyFixed, "const words = ['one'];\n") + "const words = ['one'];\n",
			},
			fixed: map[string]string{
				"Each.ts": "const one = 1;\nexport const two = one;\n" + guardedOwnsFormatted + guardedHandler +
					strings.TrimPrefix(guardedCallerBodyFixed, "const words = ['one'];\n") + "const words = ['one'];\n",
			},
			said: []string{"not fixed: the rewrite leaves TS2550", "not fixed: the rewrite leaves TS2322"},
			held: 2,
		},
		{
			name: "from two rules in one file that only leave it together, both named",
			files: map[string]string{
				"Words.ts":   guardedWordInterface + guardedWord + guardedTaker + guardedOwnsFormatted,
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said: []string{
				"not fixed: this file's fixes (@typescript-eslint/method-signature-style, prefer-const) together " +
					"leave TS2322",
				"not fixed: the rewrite leaves TS2550",
			},
			held: 3,
		},
		{
			name: "from two files that only leave it together, each naming the other",
			files: map[string]string{
				"WordInterface.ts": guardedWordInterface, "Word.ts": guardedWord,
				"Taker.ts": "import type { WordInterface } from './WordInterface';\n" +
					"import type { WordType } from './Word';\n\n" + guardedTaker,
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said: []string{
				"not fixed: the rewrite and the fixes in Word.ts together leave TS2322",
				"not fixed: the rewrite and the fixes in WordInterface.ts together leave TS2322",
			},
			held: 2,
		},
		{
			name: "in two files at once, neither of which reaches the other",
			files: map[string]string{
				"Owns.ts": guardedOwns, "Handler.ts": guardedHandler, "Caller.ts": guardedCaller,
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{
				"Owns.ts": guardedOwnsFormatted, "Caller.ts": guardedCallerFixed, "Counter.ts": guardedCounterFixed,
			},
			said: []string{
				"not fixed: the rewrite leaves TS2550", "not fixed: the rewrite leaves TS2322", "in Caller.ts",
			},
			held: 2,
		},
		{
			name: "in a file nobody fixed, which imports it",
			files: map[string]string{
				"Handler.ts": guardedHandler, "Caller.ts": guardedCallerFixed, "Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held:  1,
		},
		{
			name:  "in a file with a sound fix of its own, which it keeps",
			files: map[string]string{"Handler.ts": guardedHandler, "Caller.ts": guardedCaller},
			fixed: map[string]string{"Caller.ts": guardedCallerFixed},
			said:  []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held:  1,
		},
		{
			name: "through a file between them",
			files: map[string]string{
				"Handler.ts": guardedHandler, "Between.ts": "export type { HandlerInterface } from './Handler';\n",
				"Caller.ts":  strings.Replace(guardedCallerFixed, "./Handler", "./Between", 1),
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held:  1,
		},
		{
			name: "several imports away, past fixes of their own that land",
			files: map[string]string{
				"Handler.ts": guardedHandler,
				"Between.ts": "import type { HandlerInterface } from './Handler';\n\nlet between = 1;\n" +
					"export const steps = between;\nexport type NextInterface = HandlerInterface;\n",
				"Caller.ts": strings.ReplaceAll(strings.Replace(guardedCaller, "./Handler", "./Between", 1),
					"HandlerInterface", "NextInterface"),
				"Counter.ts": guardedCounter,
			},
			fixed: map[string]string{
				"Between.ts": "import type { HandlerInterface } from './Handler';\n\nconst between = 1;\n" +
					"export const steps = between;\nexport type NextInterface = HandlerInterface;\n",
				"Caller.ts": strings.ReplaceAll(strings.Replace(guardedCallerFixed, "./Handler", "./Between", 1),
					"HandlerInterface", "NextInterface"),
				"Counter.ts": guardedCounterFixed,
			},
			said: []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held: 1,
		},
		{
			name: "from a global no import leads to",
			files: map[string]string{
				"Handler.ts": strings.TrimPrefix(guardedHandler, "export "),
				"Caller.ts":  guardedCallerBodyFixed, "Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  []string{"not fixed: the rewrite leaves TS2322", "in Caller.ts"},
			held:  1,
		},
		{
			name: "beside an error that was there, which no fix is held for",
			files: map[string]string{
				"Broken.ts": "let first = 1;\n\nexport const wrong: string = first;\n",
				"Owns.ts":   guardedOwnsFormatted,
			},
			fixed:  map[string]string{"Broken.ts": "const first = 1;\n\nexport const wrong: string = first;\n"},
			held:   1,
			broken: []string{"Broken.ts TS2322"},
		},
		{
			name:   "in a project where another file doesn't parse",
			files:  map[string]string{"Owns.ts": guardedOwns, "Half.ts": "export const half: number = ;\n"},
			fixed:  map[string]string{"Owns.ts": guardedOwnsFormatted},
			held:   1,
			broken: []string{"Half.ts TS1109"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			var changing []string
			for name := range testCase.fixed {
				changing = append(changing, name)
			}
			slices.Sort(changing)
			for _, mode := range []struct {
				name      string
				arguments []string
				writes    bool
			}{
				{"a plain run", nil, true},
				{"--fix", []string{"--fix", "--format"}, true},
				{"--no-fix", []string{"--no-fix"}, false},
			} {
				test.Run(mode.name, func(test *testing.T) {
					test.Parallel()
					root := writeGuardedProject(test, testCase.files)
					output, exitCode := runInProcess(test, root, nil, append(mode.arguments, "--verbose")...)
					if exitCode != 1 {
						test.Errorf("exit %d with a repair held, want 1\n%s", exitCode, output)
					}
					// A run that stops at its types says nothing of a finding, so its footer alone counts the held.
					if len(testCase.broken) == 0 || mode.name == "--fix" {
						for _, said := range testCase.said {
							if !strings.Contains(output, said) {
								test.Errorf("the run doesn't say %q\n%s", said, output)
							}
						}
						if count := strings.Count(output, "· not fixed: "); count != testCase.held {
							test.Errorf("%d findings say they weren't fixed, want %d\n%s", count, testCase.held, output)
						}
					}
					var changed []string
					for name, text := range testCase.files {
						want, changes := testCase.fixed[name]
						if !changes || !mode.writes {
							want = text
						}
						if got := readForTest(test, filepath.Join(root, name)); got != want {
							test.Errorf("%s holds:\n%s\nwant:\n%s\n%s", name, got, want, output)
						}
						if wouldRewrite(output, name) {
							changed = append(changed, name)
						}
					}
					slices.Sort(changed)
					if !mode.writes && !slices.Equal(changed, changing) {
						test.Errorf("--no-fix names %v as changing, want %v\n%s", changed, changing, output)
					}
					after, _ := runInProcess(test, root, nil, "--types", "--json", "--no-cache")
					var broken []string
					for line := range strings.Lines(after) {
						_, code, isTypeError := strings.Cut(line, `"rule":"TS`)
						for name := range testCase.files {
							if isTypeError && strings.Contains(line, "/"+name+`"`) {
								broken = append(broken, name+" TS"+code[:strings.Index(code, `"`)])
							}
						}
					}
					if !slices.Equal(broken, testCase.broken) {
						test.Errorf("the project ends with the type errors %v, want %v\n%s",
							broken, testCase.broken, output)
					}
				})
			}
		})
	}
}

// A run out of trials holds more than the fix to blame and never less, so no way it ends leaves a type error: the fixes
// nearest the error, then all its file reaches, then every one of the run (#2srp9gn).
func TestTheGuardHoldsMoreWithoutTrials(test *testing.T) {
	test.Parallel()
	reached := map[string]string{
		"Handler.ts": guardedHandler,
		"Between.ts": "import type { HandlerInterface } from './Handler';\n\nlet between = 1;\n" +
			"export const steps = between;\nexport type NextInterface = HandlerInterface;\n",
		"Caller.ts": strings.ReplaceAll(strings.Replace(guardedCaller, "./Handler", "./Between", 1),
			"HandlerInterface", "NextInterface"),
		"Counter.ts": guardedCounter,
	}
	both := map[string]string{
		"Both.ts": "let one = 1;\nexport const two = one;\n" + guardedOwnsFormatted, "Counter.ts": guardedCounter,
	}
	for _, testCase := range []struct {
		name   string
		trials string
		files  map[string]string
		fixed  map[string]string
		said   string
		held   int
	}{
		{
			name: "the file's own", trials: "0", files: both,
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  "not fixed: this file's fixes (prefer-const, prefer-object-has-own) together leave TS2550", held: 2,
		},
		{
			name: "what is left of a search cut short", trials: "2", files: both,
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  "not fixed: this run's fixes together leave TS2550", held: 2,
		},
		{
			name: "the nearest, then the next, and none past the one to blame", trials: "0",
			files: map[string]string{
				"Far.ts": "let far = 1;\nexport const farther = far;\nexport type FarType = number;\n",
				"Handler.ts": "import type { FarType } from './Far';\n\nexport type HandlerFarType = FarType;\n" +
					guardedHandler,
				"Between.ts": reached["Between.ts"],
				"Caller.ts":  strings.Replace(reached["Caller.ts"], "let words", "const words", 1),
			},
			fixed: map[string]string{
				"Far.ts": "const far = 1;\nexport const farther = far;\nexport type FarType = number;\n",
			},
			said: "not fixed: the rewrite leaves TS2322", held: 2,
		},
		{
			name: "nothing past the file's own when a trial says nothing yet", trials: "1", files: reached,
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  "not fixed: this run's fixes together leave TS2322", held: 3,
		},
		{
			name: "all the file reaches", trials: "0", files: reached,
			fixed: map[string]string{"Counter.ts": guardedCounterFixed},
			said:  "not fixed: this run's fixes together leave TS2322", held: 3,
		},
		{
			name: "every one of the run's", trials: "0",
			files: map[string]string{
				"Handler.ts": strings.TrimPrefix(guardedHandler, "export "),
				"Caller.ts":  guardedCallerBodyFixed, "Counter.ts": guardedCounter,
			},
			fixed: map[string]string{"Counter.ts": "let counter = 1;\nexport const count = counter;\n"},
			said:  "not fixed: this run's fixes together leave TS2322", held: 2,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, testCase.files)
			output, _ := runCohereInProcessWithEnvironment(test, root,
				[]string{testFixTrialsVariable + "=" + testCase.trials}, "--fix", "--format")
			if held := strings.Count(output, "· not fixed: "); held != testCase.held ||
				!strings.Contains(output, testCase.said) {
				test.Errorf("%d findings say they weren't fixed, want %d and %q\n%s",
					held, testCase.held, testCase.said, output)
			}
			for name, text := range testCase.files {
				if fixed, isFixed := testCase.fixed[name]; isFixed {
					text = fixed
				}
				if got := readForTest(test, filepath.Join(root, name)); got != text {
					test.Errorf("%s holds:\n%s\nwant:\n%s\n%s", name, got, text, output)
				}
			}
			if after, exitCode := runInProcess(test, root, nil, "--types", "--no-cache"); exitCode != 0 {
				test.Errorf("the run left a type error:\n%s\n%s", after, output)
			}
		})
	}
}

// An error the formatter leaves is no fix's doing, so no fix is held for it, and `--no-fix` says the same. A comment
// that expects an error on the next line stops covering it when the formatter breaks that line up. A fix that leaves
// the same error elsewhere in the file is still held: what is forgiven is what is there with no fix in.
func TestAnErrorNoFixLeavesHoldsNone(test *testing.T) {
	test.Parallel()
	const long = "// @ts-expect-error -- the third isn't a number\n" +
		"export const together = [Math.max(100000000000, 200000000000, 'three'), " +
		"Math.max(400000000000, 500000000000), Math.max(600000000000)];\n"
	const unused = "TS2578"
	narrowed := "let word = 'one';\n// @ts-expect-error -- the word can be any\nexport const one: 'one' = word;\n"
	for name, row := range map[string]struct {
		text string
		held bool
	}{
		"a sound fix beside it":             {guardedCounter + long, false},
		"a fix that leaves another like it": {narrowed + long, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for _, arguments := range [][]string{{"--fix", "--format"}, {"--no-fix"}} {
				root := writeGuardedProject(test, map[string]string{"Long.ts": row.text})
				output, _ := runInProcess(test, root, nil, append(slices.Clone(arguments), "--verbose")...)
				if held := strings.Contains(output, "· not fixed: the rewrite leaves "+unused); held != row.held {
					test.Errorf("%v: a fix was held: %t, want %t\n%s", arguments, held, row.held, output)
				}
				if arguments[0] == "--no-fix" {
					continue
				}
				fixed := readForTest(test, filepath.Join(root, "Long.ts"))
				if strings.Contains(fixed, "let ") != row.held {
					test.Errorf("the file ends as:\n%s\n%s", fixed, output)
				}
				after, _ := runInProcess(test, root, nil, "--types", "--no-cache")
				if said := strings.Count(after, unused); said != 1 {
					test.Errorf("the project ends with %d of the formatter's error, want its one:\n%s\n%s",
						said, after, fixed)
				}
			}
		})
	}
}

// A file the program holds under a link too has its errors and its findings under both names. Each finding of a fix to
// blame says it was held, and a file that imports the link keeps its own sound fix.
func TestAFixIsHeldUnderEachNameOfItsFile(test *testing.T) {
	test.Parallel()
	for _, link := range []string{"Another.ts", "Zebra.ts"} {
		files := map[string]string{
			"Handler.ts": guardedHandler + guardedOwnsFormatted,
			"Caller.ts":  strings.Replace(guardedCaller, "./Handler", "./"+strings.TrimSuffix(link, ".ts"), 1),
		}
		root := writeGuardedProject(test, files)
		if linkError := os.Symlink("Handler.ts", filepath.Join(root, link)); linkError != nil {
			test.Fatal(linkError)
		}
		output, _ := runInProcess(test, root, nil, "--verbose")
		for name, want := range map[string]string{
			"Handler.ts": files["Handler.ts"], link: files["Handler.ts"],
			"Caller.ts": strings.Replace(files["Caller.ts"], "let words", "const words", 1),
		} {
			if got := readForTest(test, filepath.Join(root, name)); got != want {
				test.Errorf("with the link %s, %s holds:\n%s\nwant:\n%s\n%s", link, name, got, want, output)
			}
		}
		for _, leaves := range []string{"TS2550", "TS2322"} {
			if said := strings.Count(output, "· not fixed: the rewrite leaves "+leaves); said != 2 {
				test.Errorf("with the link %s, %d findings say their fix leaves %s, want one under each name:\n%s",
					link, said, leaves, output)
			}
		}
	}
}

// Files that can't affect one another are searched in the same trials, so many broken files take as many trials as one.
func TestFilesApartShareTheirTrials(test *testing.T) {
	test.Parallel()
	trialsOver := func(count int) string {
		files := map[string]string{"Counter.ts": guardedCounter}
		for index := range count {
			files[fmt.Sprintf("Owns%d.ts", index)] = "let one = 1;\nexport const two = one;\n" + guardedOwns
		}
		output, _ := runInProcess(test, writeGuardedProject(test, files), nil, "--fix", "--format", "--verbose")
		_, after, _ := strings.Cut(output, fmt.Sprintf("%d held, in 2 rounds, ", count))
		trials, _, said := strings.Cut(after, " trials in ")
		if !said {
			test.Fatalf("a run over %d broken files doesn't say its trials:\n%s", count, output)
		}
		return trials
	}
	if one, eight := trialsOver(1), trialsOver(8); one != eight {
		test.Errorf("eight broken files took %s trials, and one took %s", eight, one)
	}
}

// The guard's type check is left for the next run to replay, by a plain run that reads it for its own types phase and
// by `--fix` alone, which asks for no type check.
func TestTheGuardsCheckIsKeptForTheNextRun(test *testing.T) {
	test.Parallel()
	// Formatting is left out, since it would rewrite the fixture's tsconfig, whose bytes the types are recorded
	// under.
	for _, arguments := range [][]string{{"--no-format"}, {"--fix", "--no-format"}} {
		root := writeGuardedProject(test, map[string]string{
			"Counter.ts": guardedCounter, "Handler.ts": guardedHandler, "Caller.ts": guardedCallerFixed,
			"Plain.ts": "export const plain = 1;\n",
		})
		if held, exitCode := runInProcess(test, root, nil, arguments...); exitCode != 1 {
			test.Fatalf("%v: exit %d with a repair held, want 1\n%s", arguments, exitCode, held)
		}
		next, _ := runInProcess(test, root, nil, "--types", "--verbose")
		if !strings.Contains(next, "4 of 4 files' semantic diagnostics replayed from cache") {
			test.Errorf("after %v the next type check doesn't replay all four files:\n%s", arguments, next)
		}
	}
}

// A held repair of a rule at `warn` is said and fails no run, in each way a run fixes: `--fix` alone counts its held
// findings itself, and once counted the warnings among them as failures.
func TestAHeldWarningFailsNoRun(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{nil, {"--fix"}, {"--no-fix"}} {
		root := writeGuardedProject(test, map[string]string{
			"Owns.ts": guardedOwnsFormatted,
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends":[],"rules":{"prefer-object-has-own":"warn"}}`),
		})
		output, exitCode := runInProcess(test, root, nil, append(slices.Clone(arguments), "--no-format")...)
		if exitCode != 0 || !strings.HasPrefix(lastLineOf(output), "✓") {
			test.Errorf("%v: exit %d with only a warning held, want 0 and a passing footer\n%s",
				arguments, exitCode, output)
		}
		if !strings.Contains(output, "warn prefer-object-has-own") || !strings.Contains(output, "· not fixed: ") {
			test.Errorf("%v: the run doesn't say the warning and that it wasn't fixed\n%s", arguments, output)
		}
	}
}

// lastLineOf is output's last line, a run's footer.
func lastLineOf(output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	return lines[len(lines)-1]
}

// A hold no finding names is a warning when every rule it is from is one in the file, and an error when any isn't.
func TestAHoldFromWarningsAloneIsAWarning(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":[],"rules":{"no-debugger":"warn","prefer-const":"error"}}`),
	})
	configuration, loadError := settings.Load(filepath.Join(root, "Cohere.ts"))
	if loadError != nil {
		test.Fatal(loadError)
	}
	for _, testCase := range []struct {
		rules []string
		want  string
	}{
		{[]string{"no-debugger"}, "warn"},
		{[]string{"no-debugger", "prefer-const"}, "error"},
		{[]string{"unnamed"}, "error"},
	} {
		held := unnamedHold{fileName: filepath.Join(root, "a.ts"), rules: testCase.rules}
		finding := unnamedHoldFinding(held, configuration)
		if finding.Severity != testCase.want {
			test.Errorf("a hold by %v is a %s, want %s", testCase.rules, finding.Severity, testCase.want)
		}
	}
}

// A run that writes lets go of the program it walked before it builds the one over its fixes, however it fixes and
// whether or not a fix is kept, and every phase after still reads a program. One that writes nothing keeps it, since
// its later phases report on it.
func TestTheGuardLetsGoOfTheWalkedProgram(test *testing.T) {
	test.Parallel()
	const walked = "let go: the walked program is gone"
	keptOne := map[string]string{"Owns.ts": guardedOwns, "Counter.ts": guardedCounter}
	heldAll := map[string]string{"Owns.ts": guardedOwnsFormatted}
	for name, row := range map[string]struct {
		files     map[string]string
		arguments []string
		letsGo    int
		says      string
	}{
		"plain": {files: keptOne, letsGo: 1, says: "graph rebuilt in"},
		"plain, every fix held": {
			files: heldAll, arguments: []string{"--no-format"}, letsGo: 1, says: "no fix was kept",
		},
		"--fix": {files: keptOne, arguments: []string{"--fix"}, letsGo: 1},
		"--fix, then unused": {
			files: heldAll, arguments: []string{"--fix", "--no-format", "--unused"}, letsGo: 1, says: "no fix was kept",
		},
		"--no-fix": {files: keptOne, arguments: []string{"--no-fix"}},
		"plain, without cache": {
			files: keptOne, arguments: []string{"--no-cache"}, letsGo: 1, says: "graph rebuilt in",
		},
		"every fix held, without cache": {
			files: heldAll, arguments: []string{"--no-format", "--no-cache"}, letsGo: 1, says: "no fix was kept",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, row.files)
			output, _ := runCohereInProcessWithEnvironment(test, root, []string{testLetGoVariable + "=1"},
				row.arguments...)
			if said := strings.Count(output, walked); said != row.letsGo {
				test.Errorf("the run let go of the walked program %d times, want %d:\n%s", said, row.letsGo, output)
			}
			// Every row holds a fix, so each run refuses a program over fixes too.
			if !strings.Contains(output, "let go: the refused program is gone") ||
				strings.Contains(output, "still held") {
				test.Errorf("a program the run is done with is still held:\n%s", output)
			}
			if !strings.Contains(output, "checked the types of") {
				test.Errorf("the guard judged nothing, so this run says nothing of it:\n%s", output)
			}
			if !strings.Contains(output, row.says) {
				test.Errorf("the run doesn't say %q:\n%s", row.says, output)
			}
		})
	}
}
