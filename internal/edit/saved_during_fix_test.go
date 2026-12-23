package edit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// savedLine is what somebody adds to a file while the fix pass works on it (#8x4e32d).
const savedLine = "// mine\n"

// saveInto appends savedLine to fileName, as somebody's save during the run would.
func saveInto(test *testing.T, fileName string) {
	test.Helper()
	text := readText(test, fileName)
	if writeError := os.WriteFile(fileName, []byte(text+savedLine), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// fileHolding is a file named name in a directory of its own, holding text.
func fileHolding(test *testing.T, name string, text string) string {
	test.Helper()
	fileName := filepath.Join(test.TempDir(), name)
	if writeError := os.WriteFile(fileName, []byte(text), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return fileName
}

// assertAlone fails when anything stands beside fileName, as a refused write's temp file would.
func assertAlone(test *testing.T, fileName string) {
	test.Helper()
	entries, readError := os.ReadDir(filepath.Dir(fileName))
	if readError != nil {
		test.Fatal(readError)
	}
	if len(entries) > 1 {
		test.Fatalf("something was left beside %s: %v", fileName, entries)
	}
}

// proposeConst proposes `const` for the first `let` of the text it is handed, one fix a pass, and calls asked with the
// number of each ask before it answers.
func proposeConst(asked func(ask int)) Propose {
	ask := 0
	return func(_ string, text string) ([]Proposal, error) {
		ask++
		asked(ask)
		position := strings.Index(text, "let ")
		if position < 0 {
			return nil, nil
		}
		return []Proposal{{
			RuleName: "prefer-const",
			Fixes:    []rule.Fix{{Text: "const", Range: core.NewTextRange(position, position+3)}},
		}}, nil
	}
}

// squeezed is a stand-in formatter: it takes one space for two, and calls formatting before it answers.
func squeezed(formatting func(ask int)) Transform {
	ask := 0
	return func(_ string, text string, _ *ast.SourceFile) (string, error) {
		ask++
		formatting(ask)
		return strings.ReplaceAll(text, "  ", " "), nil
	}
}

// A line saved while a file is being fixed or formatted is still there when the run ends, and the run's own work lands
// on the text that was saved. Each case saves at another moment between the read and the write: during the first pass,
// during a later pass, whose text rests on what the first made, and while the formatter works, after a fix and alone,
// in a file with rules and in one without. Each fails without the look right before the rename: the save is gone.
func TestAFileSavedWhileItIsFixedKeepsWhatWasSaved(test *testing.T) {
	test.Parallel()
	never := func(int) { /* Nobody saves the file at this moment. */ }
	for _, testCase := range []struct {
		name, fileName, text, want string
		savesOnPass, savesOnFormat int
		fixes, formats             bool
	}{
		{name: "during the first pass", fileName: "a.ts", text: "let  a = 1;\n", want: "const  a = 1;\n",
			fixes: true, savesOnPass: 1},
		{name: "during a later pass", fileName: "a.ts", text: "let  a = 1;\nlet  b = 2;\n",
			want: "const  a = 1;\nconst  b = 2;\n", fixes: true, savesOnPass: 2},
		{name: "while a fixed file is formatted", fileName: "a.ts", text: "let  a = 1;\n", want: "const a = 1;\n",
			fixes: true, formats: true, savesOnFormat: 1},
		{name: "while a file is only formatted", fileName: "a.ts", text: "const  a = 1;\n", want: "const a = 1;\n",
			formats: true, savesOnFormat: 1},
		{name: "while a stylesheet is formatted", fileName: "a.css", text: ".a  {}\n", want: ".a {}\n",
			formats: true, savesOnFormat: 1},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fileName := fileHolding(test, testCase.fileName, testCase.text)
			savingOn := func(moment int) func(int) {
				if moment == 0 {
					return never
				}
				return func(ask int) {
					if ask == moment {
						saveInto(test, fileName)
					}
				}
			}
			propose := func(string, string) ([]Proposal, error) { return nil, nil }
			if testCase.fixes {
				propose = proposeConst(savingOn(testCase.savesOnPass))
			}
			var transform Transform
			if testCase.formats {
				transform = squeezed(savingOn(testCase.savesOnFormat))
			}

			result, fixError := FixAndTransformFile(rootOf(test, fileName), fileName, propose, transform, 0)
			if fixError != nil {
				test.Fatal(fixError)
			}
			if held, want := readText(test, fileName), testCase.want+savedLine; held != want {
				test.Fatalf("the file holds:\n%s\nwant:\n%s", held, want)
			}
			if !result.Changed || !result.ChangedDuringRun || result.LeftAsSaved {
				test.Fatalf("want it written and named as changed during the run, got %+v", result)
			}
			assertAlone(test, fileName)
		})
	}
}

// A file saved again before every write is left as it was last saved after WriteAttemptLimit tries, and named: the
// fixer neither wins the race nor runs it for as long as somebody types.
func TestAFileSavedBeforeEveryWriteIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "let  a = 1;\n")
	tries := 0
	result, fixError := FixAndTransformFile(
		rootOf(test, fileName),
		fileName,
		func(string, string) ([]Proposal, error) { return nil, nil },
		squeezed(func(int) {
			tries++
			saveInto(test, fileName)
		}),
		0,
	)
	if fixError != nil {
		test.Fatal(fixError)
	}
	if tries != WriteAttemptLimit {
		test.Fatalf("the file was tried %d times, want %d", tries, WriteAttemptLimit)
	}
	if held, want := readText(test, fileName), "let  a = 1;\n"+strings.Repeat(savedLine, tries); held != want {
		test.Fatalf("the file holds:\n%s\nwant every save and nothing of the run's:\n%s", held, want)
	}
	if result.Changed || !result.LeftAsSaved || len(result.Applied) != 0 {
		test.Fatalf("want it left as saved and nothing claimed, got %+v", result)
	}
	summary := Summarize([]FileResult{result})
	if !slices.Equal(summary.LeftAsSaved, []string{fileName}) || summary.FilesChanged != 0 ||
		!strings.Contains(summary.String(), "1 left as saved during the run") {
		test.Fatalf("the summary does not name the file: %v, %q", summary.LeftAsSaved, summary.String())
	}
	assertAlone(test, fileName)
}

// A file saved half typed during the run cannot be fixed again, so it is left as saved and says why, rather than
// counted as only unreadable: the run it happened to has not finished with that file.
func TestAFileSavedHalfTypedIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "const  a = 1;\n")
	halfTyped := "const  a = 1;\nconst b = (\n"
	result, fixError := FixAndTransformFile(
		rootOf(test, fileName),
		fileName,
		func(string, string) ([]Proposal, error) { return nil, nil },
		squeezed(func(int) {
			if writeError := os.WriteFile(fileName, []byte(halfTyped), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}),
		0,
	)
	if fixError == nil || !strings.Contains(fixError.Error(), "does not parse") {
		test.Fatalf("want the parse failure said, got %v", fixError)
	}
	if held := readText(test, fileName); held != halfTyped || !result.LeftAsSaved {
		test.Fatalf("want it left as saved and named, got LeftAsSaved %v and:\n%s", result.LeftAsSaved, held)
	}
}

// A file saved during the run whose next write fails keeps what was saved, and is named as left so beside the failure.
func TestAFileSavedThenUnwritableIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	if os.Geteuid() == 0 {
		test.Skip("root writes into a folder that allows no writing")
	}
	fileName := fileHolding(test, "a.ts", "const  a = 1;\n")
	directory := filepath.Dir(fileName)
	test.Cleanup(func() {
		if changeModeError := os.Chmod(directory, 0o755); changeModeError != nil {
			test.Error(changeModeError)
		}
	})
	result, fixError := FixAndTransformFile(
		rootOf(test, fileName),
		fileName,
		func(string, string) ([]Proposal, error) { return nil, nil },
		squeezed(func(ask int) {
			if ask == 1 {
				saveInto(test, fileName)
				return
			}
			if changeModeError := os.Chmod(directory, 0o555); changeModeError != nil {
				test.Fatal(changeModeError)
			}
		}),
		0,
	)
	if fixError == nil || !strings.Contains(fixError.Error(), "writing") {
		test.Fatalf("want the failed write said, got %v", fixError)
	}
	if held, want := readText(test, fileName), "const  a = 1;\n"+savedLine; held != want {
		test.Fatalf("the file holds:\n%s\nwant what was saved:\n%s", held, want)
	}
	if result.Changed || !result.ChangedDuringRun || !result.LeftAsSaved {
		test.Fatalf("want it named as left as saved, got %+v", result)
	}
}

// A file that never parsed and nobody touched is not one somebody saved.
func TestAFileThatNeverParsedIsNotLeftAsSaved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "const b = (\n")
	result, fixError := FixFile(rootOf(test, fileName), fileName, proposeConst(func(int) { /* Nobody saves. */ }), 0)
	if fixError == nil || result.LeftAsSaved || result.ChangedDuringRun {
		test.Fatalf("want only the parse failure, got %v and %+v", fixError, result)
	}
}

// A file removed while it is being fixed stays removed: writing it would bring back what somebody deleted.
func TestAFileRemovedWhileItIsFixedStaysRemoved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "const  a = 1;\n")
	_, fixError := FixAndTransformFile(
		rootOf(test, fileName),
		fileName,
		func(string, string) ([]Proposal, error) { return nil, nil },
		squeezed(func(int) {
			if removeError := os.Remove(fileName); removeError != nil && !errors.Is(removeError, os.ErrNotExist) {
				test.Fatal(removeError)
			}
		}),
		0,
	)
	if fixError == nil {
		test.Fatal("a file removed during the run was reported as fixed")
	}
	if _, statError := os.Lstat(fileName); !errors.Is(statError, os.ErrNotExist) {
		test.Fatalf("the removed file is back: %v", statError)
	}
}

// Two runs over one tree make the same text from the same text. The second finds the first's write where it was about
// to make its own, which is that file done, and neither somebody's save nor a reason to try again or fail.
func TestAFileAnotherRunWroteTheSameIsDone(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "const  a = 1;\n")
	tries := 0
	result, fixError := FixAndTransformFile(
		rootOf(test, fileName),
		fileName,
		func(string, string) ([]Proposal, error) { return nil, nil },
		squeezed(func(int) {
			tries++
			if writeError := os.WriteFile(fileName, []byte("const a = 1;\n"), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}),
		0,
	)
	if fixError != nil {
		test.Fatal(fixError)
	}
	if held := readText(test, fileName); held != "const a = 1;\n" {
		test.Fatalf("the file holds:\n%s", held)
	}
	// Changed, since the file no longer holds what the program read, whichever run put it there.
	if tries != 1 || !result.Changed || result.ChangedDuringRun || result.LeftAsSaved {
		test.Fatalf("want it done in one try with nothing said to have changed, got %d tries and %+v", tries, result)
	}
	assertAlone(test, fileName)
}

// WriteAtomically itself refuses a file that holds anything but the text the new text was made from, so no caller can
// write over a save by going around the fix pass. The refusal names the file and leaves nothing beside it.
func TestWriteAtomicallyRefusesAFileThatHoldsOtherText(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "const a = 2;\n")
	writeError := WriteAtomically(rootOf(test, fileName), fileName, "const  a = 1;\n", "const a = 1;\n")
	var changed *ChangedFileError
	if !errors.As(writeError, &changed) || changed.File != fileName {
		test.Fatalf("want a *ChangedFileError naming %s, got %v", fileName, writeError)
	}
	if held := readText(test, fileName); held != "const a = 2;\n" {
		test.Fatalf("the refused write changed the file to:\n%s", held)
	}
	assertAlone(test, fileName)
}
