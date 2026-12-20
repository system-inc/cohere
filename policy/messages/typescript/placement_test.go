package typescript

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/policy"
)

// misplacedMessageFiles lists each file in files whose place does not fit the languages its `rules` names: a file
// naming TypeScript alone belongs in policy/messages/typescript (typeScriptFolder), and one naming any other language
// in policy/messages.
func misplacedMessageFiles(files fs.FS, typeScriptFolder bool, folder string) ([]string, error) {
	names, globError := fs.Glob(files, "*.json")
	if globError != nil {
		return nil, globError
	}
	var misplaced []string
	for _, name := range names {
		data, readFileError := fs.ReadFile(files, name)
		if readFileError != nil {
			return nil, readFileError
		}
		var file struct {
			Rules map[string]string `json:"rules"`
		}
		if unmarshalError := json.Unmarshal(data, &file); unmarshalError != nil {
			return nil, fmt.Errorf("%s: %w", name, unmarshalError)
		}
		languages := make([]string, 0, len(file.Rules))
		for language := range file.Rules {
			languages = append(languages, language)
		}
		slices.Sort(languages)
		typeScriptAlone := slices.Equal(languages, []string{policy.MessageLanguageTypeScript})
		if typeScriptAlone != typeScriptFolder {
			where := "policy/messages"
			if typeScriptAlone {
				where = "policy/messages/typescript"
			}
			misplaced = append(misplaced, fmt.Sprintf(
				"%s/%s names %s, so it belongs in %s: a file that changes language moves in the same change",
				folder, name, strings.Join(languages, " and "), where,
			))
		}
	}
	return misplaced, nil
}

// TestEveryMessageFileIsWhereItsLanguagesPlaceIt: a file that speaks for TypeScript alone is in
// policy/messages/typescript and every other file is in policy/messages, so the embed the Go and text rules link holds
// nothing only TypeScript reads and the TypeScript rules' embed holds nothing another language does (#m6wfcwn). A rule
// renamed into or out of a language moves its file in the same change, and this fails until it does.
func TestEveryMessageFileIsWhereItsLanguagesPlaceIt(test *testing.T) {
	test.Parallel()
	for _, folder := range []struct {
		name         string
		files        fs.FS
		typeScriptIn bool
	}{
		{"policy/messages", policy.MessageFiles(), false},
		{"policy/messages/typescript", MessageFiles(), true},
	} {
		names, globError := fs.Glob(folder.files, "*.json")
		if globError != nil || len(names) == 0 {
			test.Fatalf("%s holds no message file (%v), so this test compared nothing", folder.name, globError)
		}
		misplaced, misplacedError := misplacedMessageFiles(folder.files, folder.typeScriptIn, folder.name)
		if misplacedError != nil {
			test.Fatal(misplacedError)
		}
		for _, each := range misplaced {
			test.Error(each)
		}
	}
}

// TestMisplacedMessageFilesAreFoundByWhatTheirRulesName: one file in the wrong folder is named, in either direction,
// and one in its place is not.
func TestMisplacedMessageFilesAreFoundByWhatTheirRulesName(test *testing.T) {
	test.Parallel()
	files := fstest.MapFS{
		"alone.json": {Data: []byte(`{"rules": {"TypeScript": "base/alone"}}`)},
		"twin.json":  {Data: []byte(`{"rules": {"TypeScript": "base/twin", "Go": "go/twin"}}`)},
	}
	inTypeScriptFolder, inTypeScriptFolderError := misplacedMessageFiles(files, true, "policy/messages/typescript")
	if inTypeScriptFolderError != nil {
		test.Fatal(inTypeScriptFolderError)
	}
	if len(inTypeScriptFolder) != 1 || !strings.Contains(inTypeScriptFolder[0], "twin.json names Go and TypeScript") ||
		!strings.Contains(inTypeScriptFolder[0], "belongs in policy/messages:") {
		test.Errorf("a twin file in the TypeScript folder is reported as %q", inTypeScriptFolder)
	}
	inPolicy, inPolicyError := misplacedMessageFiles(files, false, "policy/messages")
	if inPolicyError != nil {
		test.Fatal(inPolicyError)
	}
	if len(inPolicy) != 1 || !strings.Contains(inPolicy[0], "alone.json names TypeScript") ||
		!strings.Contains(inPolicy[0], "belongs in policy/messages/typescript") {
		test.Errorf("a TypeScript-only file in policy/messages is reported as %q", inPolicy)
	}
}
