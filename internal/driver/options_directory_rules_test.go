//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A directory a rule's options name is an input of the run (#ydws4je). nexus/import-require-path-alias refuses a
// repositoryRoot that isn't there, so once it goes, a cached run stops as an uncached one does rather than replay the
// verdict from before. Nothing else the run read lies in the directory or beside it, so nothing else can say it went.
func TestARunIsNotReplayedOnceADirectoryItsOptionsNameIsGone(test *testing.T) {
	test.Parallel()
	const quiet = `"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`
	const aliased = `"nexus/import-require-path-alias":["error",{"repositoryRoot":"./packages/shop",` +
		`"aliases":[{"directory":".","alias":"@shop"}]}]`
	const root = "packages/shop"
	const ownFile = `"source/a.ts"`
	for _, row := range []struct {
		name string

		// settings is each settings file, by its path in the fixture.
		settings map[string]string

		// files is the program's files, as its tsconfig lists them.
		files string

		// readAhead is whether the run's own settings are read beside the build.
		readAhead bool

		// directory is the directory the options name.
		directory string

		// replacement is written where the directory was, when a file takes its place.
		replacement string
	}{
		{
			name:      "settings read after the build",
			settings:  map[string]string{"Cohere.ts": `{"rules":{` + quiet + aliased + `}}`},
			files:     ownFile,
			directory: root,
		},
		{
			name: "settings read beside the build",
			settings: map[string]string{
				"Cohere.ts": `{"extends":["cohere:react"],"rules":{` + quiet + aliased + `}}`,
			},
			files:     ownFile,
			readAhead: true,
			directory: root,
		},
		{
			name: "a nested repository's settings",
			settings: map[string]string{
				"Cohere.ts":                `{"rules":{` + quiet + `"no-debugger":"error"}}`,
				"source/library/Cohere.ts": `{"rules":{` + quiet + aliased + `}}`,
			},
			files:     ownFile + `,"source/library/Library.ts"`,
			directory: "source/library/" + root,
		},
		{
			name:        "a file takes the directory's place",
			settings:    map[string]string{"Cohere.ts": `{"rules":{` + quiet + aliased + `}}`},
			files:       ownFile,
			directory:   root,
			replacement: "a file\n",
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			// The program names its files, since a folder it includes is listed whole, the nested repository's in it.
			fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
				`"module":"esnext","moduleResolution":"bundler"},"files":[`+row.files+`]}`)
			for path, contents := range row.settings {
				fixture.write(path, settings_fixture.CohereTypeScript(contents))
				if folder := filepath.Dir(path); folder != "." {
					fixture.write(filepath.Join(folder, ".git/HEAD"), "ref: refs/heads/main\n")
					fixture.write(filepath.Join(folder, "Library.ts"), "export const library = 1;\n")
				}
			}
			if row.readAhead {
				fixture.requireConfigurationReadAhead()
			}
			directory := filepath.Join(fixture.root, row.directory)
			if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			fixture.commit()
			// The run that is recorded replays the first one's findings, so it judges no file by these options.
			replayedOnce(test, fixture)

			if removeError := os.Remove(directory); removeError != nil {
				test.Fatal(removeError)
			}
			if row.replacement != "" {
				fixture.write(row.directory, row.replacement)
			}
			warm := requireWarmMatchesCold(test, fixture, "the directory went")
			if !strings.Contains(warm, "repositoryRoot") {
				test.Fatalf("a run with no such directory doesn't name the option, so this shows nothing:\n%s", warm)
			}
		})
	}
}
