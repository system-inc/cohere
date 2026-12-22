package driver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// cacheRecord is what a run's summary says it took from the cache.
type cacheRecord struct {
	Replayed      bool `json:"replayed"`
	FilesReplayed int  `json:"filesReplayed"`
	TypesReplayed *int `json:"typesReplayed"`
}

// cacheRecordOf runs cohere over root without fixing and returns its summary's cache record.
func cacheRecordOf(test *testing.T, root string, arguments ...string) cacheRecord {
	test.Helper()
	output, _ := runCohereInProcess(test, root, append([]string{"--no-fix", "--json"}, arguments...)...)
	for line := range strings.Lines(output) {
		var record struct {
			Kind  string      `json:"kind"`
			Cache cacheRecord `json:"cache"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Kind == "summary" {
			return record.Cache
		}
	}
	test.Fatalf("the run printed no summary:\n%s", output)
	return cacheRecord{}
}

// TestASummaryCountsWhatEachRuntimesTypesReplayed: the count takes in the files each runtime's own check answered from
// its cache beside the project's, whose program checks every file. One of six is edited, so the project's five others,
// Node's three and the browser's one are replayed.
func TestASummaryCountsWhatEachRuntimesTypesReplayed(test *testing.T) {
	test.Parallel()
	files := map[string]string{"source/Page.ts": "'use client';\nexport const page: number = 1;\n"}
	for _, name := range []string{"Edited.ts", "Kept.ts", "tools/One.ts", "tools/Two.ts", "tools/Three.ts"} {
		files["source/"+name] = "export const held: number = 1;\n"
	}
	root := writeRuntimesProject(test, "{"+twoRuntimes+`,"rules":{"no-debugger":"error"}}`, files)
	cacheRecordOf(test, root)
	writeTree(test, root, map[string]string{"source/Edited.ts": "export const held: number = 'text';\n"})
	const want = 9
	stopped := cacheRecordOf(test, root)
	if stopped.TypesReplayed == nil {
		test.Fatalf("a run over three programs says %+v, want the types of %d files replayed", stopped, want)
	}
	if *stopped.TypesReplayed != want {
		test.Errorf("a run over three programs says %d files' types replayed, want %d: the project's five others, "+
			"Node's three and the browser's one", *stopped.TypesReplayed, want)
	}
}

// TestASummarySaysHowManyFilesTypesReplayed: a type error stops a run before lint, so there the type check's own count
// is the only one that says a cache was used. It is every file but the edited one, absent from a cold run and from a
// whole replay, which ran no type check.
func TestASummarySaysHowManyFilesTypesReplayed(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	const files = 8
	tree := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler"},"include":["*.ts"]}`,
		"Cohere.ts":    settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"package.json": `{"name":"fixture","private":true,"type":"module"}`,
		".gitignore":   ".cache/\n",
	}
	for index := range files {
		tree[fmt.Sprintf("c%d.ts", index)] = fmt.Sprintf("export const c%d: number = %d;\n", index, index)
	}
	writeTree(test, root, tree)
	run := func(arguments ...string) cacheRecord {
		test.Helper()
		return cacheRecordOf(test, root, arguments...)
	}
	if first := run(); first.TypesReplayed != nil {
		test.Errorf("a first run says %d files' types replayed, and it had no cache", *first.TypesReplayed)
	}
	writeTree(test, root, map[string]string{"c0.ts": "export const c0: number = 'text';\n"})
	stopped := run()
	if stopped.TypesReplayed == nil || *stopped.TypesReplayed < files-1 || stopped.FilesReplayed != 0 {
		test.Errorf("a run stopped at one file's type error says %+v, want every other file's types replayed", stopped)
	}
	if cold := run("--no-cache"); cold.TypesReplayed != nil {
		test.Errorf("a cold run says %d files' types replayed", *cold.TypesReplayed)
	}
	if whole := run(); !whole.Replayed || whole.TypesReplayed != nil {
		test.Errorf("a whole replay says %+v, want replayed and no type check counted", whole)
	}
}
