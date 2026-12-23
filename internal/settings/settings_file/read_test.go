package settings_file

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A settings file with a line comment, a block comment and a trailing comma reads as the JSON it means, each byte
// that isn't a comment or the comma where it was, so a decode error's offset is still the file's own; a missing file
// is still fs.ErrNotExist; and an unterminated comment is refused rather than read as anything (#jxjbf8z).
func TestASettingsFileIsReadAsJsonWithComments(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	written := "{\n  // why the rules are as they are\n  \"rules\": { /* none yet */ },\n}\n"
	if writeError := os.WriteFile(path, []byte(written), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	contents, readError := Read(path)
	if readError != nil {
		test.Fatal(readError)
	}
	var decoded map[string]map[string]string
	if decodeError := json.Unmarshal(contents, &decoded); decodeError != nil {
		test.Fatalf("the settings read as %q, which isn't JSON: %v", contents, decodeError)
	}
	if _, hasRules := decoded["rules"]; !hasRules || len(contents) != len(written) {
		test.Errorf("read %q from %q, want its rules with every offset kept", contents, written)
	}
	if index := strings.Index(written, "\"rules\""); string(contents[index:index+7]) != "\"rules\"" {
		test.Errorf("the rules key moved: %q", contents)
	}
	if _, missingError := Read(filepath.Join(directory, "absent.jsonc")); !errors.Is(missingError, fs.ErrNotExist) {
		test.Errorf("a missing file read as %v, want fs.ErrNotExist", missingError)
	}
	unterminated := filepath.Join(directory, "unterminated.jsonc")
	if writeError := os.WriteFile(unterminated, []byte("{ /* never ends }"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if _, unterminatedError := Read(unterminated); unterminatedError == nil {
		test.Error("an unterminated comment was read as something")
	}
}

// An entry of a JSON settings file is found where the file writes it, on its first line as on any other, as a
// Cohere.ts's is (#mjh873q).
func TestAnEntryIsFoundInEitherKindOfSettingsFile(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		path, text   string
		line, column int
		isWritten    bool
	}{
		{"base.json", `{"rules":{"no-var":"error"}}`, 1, 11, true},
		{"base.jsonc", "// Ours.\n{\n  \"rules\": {\n    \"no-var\": \"error\", // kept\n  },\n}\n", 4, 5, true},
		{"base.json", `{"departures":{"no-var":"Why."}}`, 0, 0, false},
		{"Cohere.ts", "export default { rules: { 'no-var': 'error' } };\n", 1, 27, true},
	} {
		line, column, isWritten := EntryPosition(row.path, row.text, "rules", "no-var")
		if line != row.line || column != row.column || isWritten != row.isWritten {
			test.Errorf("%s: found at %d:%d (%t), want %d:%d (%t)", row.text, line, column, isWritten,
				row.line, row.column, row.isWritten)
		}
	}
}
