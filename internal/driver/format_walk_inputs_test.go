package driver

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// What a format walk read and somebody takes away before the walk is declared keeps the run from being recorded: a
// record that said it was never there would be replayed over a tree the walk would judge otherwise. Each is a file no
// folder the walk listed holds, so nothing else says it went. With nothing taken away the run is recorded, unless the
// walk can't say what decided it: git's index went unread for a config no input names, and mending the config would let
// the index speak.
func TestAFileAFormatWalkReadIsNoAbsentInput(test *testing.T) {
	test.Parallel()
	const unreadIndex = "nothing, of a repository whose index the walk couldn't ask for"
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
	unreadFormat := maps.Clone(repository)
	unreadFormat["project/.git/config"] = "[extensions]\n\tobjectFormat = sha512\n"
	unreadFormat["project/.git/index"] = "DIRC"
	for _, row := range []struct {
		name  string
		files map[string]string
		taken string
	}{
		{"nothing", repository, ""},
		{unreadIndex, unreadFormat, ""},
		{"the exclude file", repository, "project/.git/info/exclude"},
		{"the folder the exclude file is in", repository, "project/.git/info"},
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
				taken := filepath.Join(above, filepath.FromSlash(row.taken))
				if removeError := os.RemoveAll(taken); removeError != nil {
					test.Fatal(removeError)
				}
			}
			invocation := isolatedInvocation()
			session := &runCacheSession{}
			invocation.runCache = session
			declareFormatWalk(invocation, walk)
			_, recordError := program.RecordRunCacheWithin(nil, "key", session.extraFiles, session.extraDirectories,
				session.extraAbsent, nil, nil, 0, program.RunStart{Clock: readSince}, nil)
			want := row.taken == "" && row.name != unreadIndex
			if isRecorded := recordError == nil && session.declined == ""; isRecorded != want {
				test.Errorf("recorded is %t (%v, declined %q), want %t", isRecorded, recordError, session.declined,
					want)
			}
		})
	}
}

// A listed walk's ignore files are inputs as it found them: one it read by its bytes, and one that wasn't there as
// absent, unless a folder the walk listed holds the place, which is that folder's to say.
func TestAListedWalksIgnoreFilesAreInputsAsItFoundThem(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	exclude, read := filepath.Join(root, ".git", "info", "exclude"), filepath.Join(root, "below", ".gitignore")
	invocation := isolatedInvocation()
	invocation.runCache = &runCacheSession{}
	declareListedWalk(invocation, []string{root}, []gitignore.LookedFor{
		{Path: filepath.Join(root, ".gitignore")}, {Path: exclude}, {Path: read, WasThere: true},
	}, trackedIgnoredIndex{})
	if session := invocation.runCache; !slices.Equal(session.extraDirectories, []string{root}) ||
		!slices.Equal(session.extraAbsent, []string{exclude}) || !slices.Equal(session.extraFiles, []string{read}) {
		test.Errorf("directories %v, absent %v and files %v, want the root, the exclude file and %s",
			session.extraDirectories, session.extraAbsent, session.extraFiles, read)
	}
}

// settingsExtending is a Cohere.ts that says nothing but which file it extends.
func settingsExtending(path string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: '" + path + "',\n} satisfies CohereConfigurationInterface;\n"
}
