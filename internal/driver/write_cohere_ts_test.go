package driver

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/modules/jsonc"
)

// movedSettings is a Cohere.jsonc as a project writes one: comments above, beside and below the object, a trailing
// comma, an ignore entry as an object, and a number.
const movedSettings = `// The project's settings.
{
	"extends": "cohere:system-inc/structure",
	"rules": {
		// Generated code names its own types.
		"consistency-require-type-suffix": "off",
	},
	"reasons": { "consistency-require-type-suffix": "The schema writes these names." },
	"ignorePatterns": [{ "pattern": "data/**", "reason": "Recorded fixtures.", "kind": "Input" }],
	"go": { "rules": { "cohere-go/consistency-no-long-file": ["error", { "max": 3000 }] } },
} // The end of the settings.
`

// The converter writes a Cohere.ts that reads as the same settings, keeps every comment, deletes the Cohere.jsonc it
// replaces, and says so.
func TestWriteCohereTsMovesASettingsFileKeepingWhatItSays(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	jsoncPath := filepath.Join(directory, settings_file.JsoncFileName)
	if writeError := os.WriteFile(jsoncPath, []byte(movedSettings), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	written, writeError := writeCohereTypeScriptIn(directory)
	if writeError != nil {
		test.Fatal(writeError)
	}
	typeScriptPath := filepath.Join(directory, settings_file.FileName)
	if want := "wrote " +
		typeScriptPath +
		" from " +
		jsoncPath +
		", which it replaces, with the same settings"; written !=
		want {
		test.Errorf("said %q, want %q", written, want)
	}
	if _, statError := os.Stat(jsoncPath); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("%s is still there: %v", jsoncPath, statError)
	}
	converted, readError := settings_file.Read(typeScriptPath)
	if readError != nil {
		test.Fatalf("the written file does not read: %v", readError)
	}
	original, standardizeError := jsonc.Standardize([]byte(movedSettings))
	if standardizeError != nil {
		test.Fatal(standardizeError)
	}
	if same, sameError := sameJson(original, converted); sameError != nil || !same {
		test.Errorf("the written file reads as %s, want the same settings as %s (%v)", converted, original, sameError)
	}
	text, textError := os.ReadFile(typeScriptPath)
	if textError != nil {
		test.Fatal(textError)
	}
	for _, comment := range []string{
		"// The project's settings.",
		"// Generated code names its own types.",
		"// The end of the settings.",
	} {
		if !strings.Contains(string(text), comment) {
			test.Errorf("the written file lost the comment %q:\n%s", comment, text)
		}
	}
}

// The converter writes nothing where a Cohere.ts is already, and nothing for a Cohere.jsonc it can't move as it says:
// one whose Cohere.ts would read as other settings, and a key written twice, which JSON reads as its last value and
// the reader refuses.
func TestWriteCohereTsRefusesWhatItCannotMoveAndWritesNothing(test *testing.T) {
	test.Parallel()
	for _, refusal := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			"a Cohere.ts already there",
			map[string]string{"Cohere.jsonc": `{"rules": {}}`, "Cohere.ts": "export default {};\n"},
			"Cohere.ts is there already, so nothing was written",
		},
		{
			// A lone surrogate reads as one replacement character through JSON and three through the TypeScript
			// reader, so the file the converter would write says another pattern, and only its read-back sees it.
			"settings that would read as others",
			map[string]string{"Cohere.jsonc": `{"ignorePatterns": ["data/\ud800**"]}`},
			"reads as other settings, so nothing was written",
		},
		{
			"a key written twice",
			map[string]string{"Cohere.jsonc": `{"rules": {}, "rules": {"no-var": "off"}}`},
			"the key `rules` is written twice in this object",
		},
	} {
		test.Run(refusal.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			for name, contents := range refusal.files {
				if writeError := os.WriteFile(
					filepath.Join(directory, name),
					[]byte(contents),
					0o644,
				); writeError != nil {
					test.Fatal(writeError)
				}
			}
			_, writeError := writeCohereTypeScriptIn(directory)
			if writeError == nil || !strings.Contains(writeError.Error(), refusal.want) {
				test.Fatalf("got %v, want a refusal holding %q", writeError, refusal.want)
			}
			for name, contents := range refusal.files {
				held, readError := os.ReadFile(filepath.Join(directory, name))
				if readError != nil || string(held) != contents {
					test.Errorf("%s changed: %q, %v", name, held, readError)
				}
			}
			if _, present := refusal.files["Cohere.ts"]; !present {
				if _, statError := os.Stat(
					filepath.Join(directory, "Cohere.ts"),
				); !errors.Is(statError, fs.ErrNotExist) {
					test.Errorf("a Cohere.ts was written: %v", statError)
				}
			}
		})
	}
}

// The proof the converter writes on compares what two documents say: a key's order and a number's spelling aside, a
// value that differs anywhere is a difference.
func TestSameJsonComparesWhatTheDocumentsSay(test *testing.T) {
	test.Parallel()
	for _, comparison := range []struct {
		left, right string
		same        bool
	}{
		{`{"a": 1, "b": [true, null]}`, `{"b": [true, null], "a": 1}`, true},
		{`{"max": 1.50}`, `{"max": 1.5}`, true},
		{`{"rules": {"no-var": "off"}}`, `{"rules": {"no-var": "error"}}`, false},
		{`{"ignorePatterns": ["a/**"]}`, `{"ignorePatterns": ["a/**", "b/**"]}`, false},
		{`{"a": 1}`, `{"a": 1, "b": null}`, false},
	} {
		same, sameError := sameJson([]byte(comparison.left), []byte(comparison.right))
		if sameError != nil || same != comparison.same {
			test.Errorf("sameJson(%s, %s) is %t, %v, want %t", comparison.left, comparison.right, same, sameError,
				comparison.same)
		}
	}
}
