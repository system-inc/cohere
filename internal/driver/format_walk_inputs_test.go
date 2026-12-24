package driver

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// What a format walk read and somebody takes away before the walk is declared keeps the run from being recorded: a
// record that said it was never there would be replayed over a tree the walk would judge otherwise. Each is a file no
// folder the walk listed holds, so nothing else says it went. With nothing taken away the run is recorded.
func TestAFileAFormatWalkReadIsNoAbsentInput(test *testing.T) {
	test.Parallel()
	repository := map[string]string{
		"shared/Shared.json":        `{"format": {"tabWidth": 4}}`,
		"project/.git/HEAD":         "ref: refs/heads/main\n",
		"project/.git/info/exclude": "stray.json\n",
		"project/Cohere.ts":         settingsExtending("../shared/Shared.json"),
		"project/stray.json":        "{}\n",
		"project/Tidy.ts":           "export const tidy = 1;\n",
	}
	// Outside every repository, the nearest settings above govern a folder, and a walk of it lists nothing they are in.
	folder := map[string]string{
		"shared/Shared.json": `{"format": {"tabWidth": 4}}`,
		"Cohere.ts":          settingsExtending("./shared/Shared.json"),
		"project/Tidy.ts":    "export const tidy = 1;\n",
	}
	for _, row := range []struct {
		name  string
		files map[string]string
		taken string
	}{
		{"nothing", repository, ""},
		{"the exclude file", repository, "project/.git/info/exclude"},
		{"a file the settings extend, above the repository", repository, "shared/Shared.json"},
		{"nothing, of a folder in no repository", folder, ""},
		{"a file the settings above a folder extend", folder, "shared/Shared.json"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			above := test.TempDir()
			root := filepath.Join(above, "project")
			writeTree(test, above, row.files)
			// Stamped in a folder of its own, since a stamp is a file written there and these folders are inputs.
			readSince, clockError := program.FilesystemClock(test.TempDir())
			if clockError != nil {
				test.Fatal(clockError)
			}
			walk, enumerateError := format_files.Enumerate(root, func(string) bool { return true })
			if enumerateError != nil {
				test.Fatal(enumerateError)
			}
			for _, file := range walk.Files {
				if filepath.Base(file) == "stray.json" {
					test.Fatal("the walk offers stray.json, so it never read the exclude file")
				}
			}
			if row.taken != "" {
				if removeError := os.Remove(filepath.Join(above, filepath.FromSlash(row.taken))); removeError != nil {
					test.Fatal(removeError)
				}
			}
			invocation := isolatedInvocation()
			session := &runCacheSession{}
			invocation.runCache = session
			declareFormatWalk(invocation, walk)
			_, recordError := program.RecordRunCacheWithin(nil, "key", session.extraFiles, session.extraDirectories,
				session.extraAbsent, nil, nil, 0, program.RunStart{Clock: readSince}, nil)
			if isRecorded := recordError == nil && session.declined == ""; isRecorded != (row.taken == "") {
				test.Errorf("recorded is %t (%v, declined %q), want it only with nothing taken away", isRecorded,
					recordError, session.declined)
			}
		})
	}
}

// An exclude file a listed walk looked for and that isn't there is an absent input, with its folder beside it where
// there is one, and an ignore file in a folder the walk listed is that folder's to say.
func TestAnExcludeFileThatIsNotThereMakesItsFolderAnInput(test *testing.T) {
	test.Parallel()
	for _, hasFolder := range []bool{true, false} {
		root := test.TempDir()
		folder := filepath.Join(root, ".git", "info")
		want := []string{root}
		if hasFolder {
			writeTree(test, root, map[string]string{".git/info/attributes": ""})
			want = append(want, folder)
		}
		exclude := filepath.Join(folder, "exclude")
		invocation := isolatedInvocation()
		invocation.runCache = &runCacheSession{}
		declareListedWalk(invocation, []string{root}, []string{filepath.Join(root, ".gitignore"), exclude},
			trackedIgnoredIndex{})
		if session := invocation.runCache; !slices.Equal(session.extraDirectories, want) ||
			!slices.Equal(session.extraAbsent, []string{exclude}) || len(session.extraFiles) != 0 {
			test.Errorf("with the folder there %t: directories %v, absent %v and files %v, want %v, the exclude file "+
				"and none", hasFolder, session.extraDirectories, session.extraAbsent, session.extraFiles, want)
		}
	}
}

// settingsExtending is a Cohere.ts that says nothing but which file it extends.
func settingsExtending(path string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: '" + path + "',\n} satisfies CohereConfigurationInterface;\n"
}
