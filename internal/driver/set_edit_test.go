package driver

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/settings/sets"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An edit to a set a project extends re-judges every file, the findings on record taken under the set's old bytes: the
// findings key hashes the bytes of each source in the chain as settings_chain reads them (settingsFingerprintOf), and
// since a program installs the sets rather than settings_chain embedding them (#fhsb5ay), the bytes keyed are the
// installed ones. The edit is whitespace alone, a change no rule sees, so only the bytes can move the key. The run
// cache is not asked: it keys the running binary, whose embed the installed sets are, so a set edited in process,
// with the binary unchanged, is a change only the findings key can see. Each run here has arguments of its own, which
// the run cache keys, so none is answered by it.
// Not parallel: it replaces the installed sets, which every other test of this package reads, and Go resumes the
// parallel tests only after every test that isn't has ended.
func TestAnEditToAnExtendedSetReJudgesTheFindingsOnRecord(test *testing.T) {
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends":"cohere:typescript","rules":{`+
		`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off"}}`))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)
	// The control: with the set unchanged, every file's findings replay, so the re-judging below is the edit's.
	if control, _ := fixture.run(true, "--no-fix", "--json"); !strings.Contains(control, `"checked":0,"cached":2,`) {
		test.Fatalf("with the set unchanged, the findings on record did not replay:\n%s", control)
	}
	settings_chain.ReplaceSetFilesForTest(test, setsWithTypeScriptEndingIn(test, " "))
	judged, _ := fixture.run(true, "--no-fix", "--json", "--phases")
	if !strings.Contains(judged, `"checked":2,"cached":0,`) ||
		!strings.Contains(
			judged,
			`"findingsMissReason":"files not replayed: 2 whose bytes, rules or settings changed"`,
		) {
		test.Errorf("an edit to the extended set replayed the findings on record:\n%s", judged)
	}
}

// setsWithTypeScriptEndingIn is the sets cohere carries with ending appended to cohere:typescript's bytes.
func setsWithTypeScriptEndingIn(test *testing.T, ending string) fstest.MapFS {
	test.Helper()
	edited := fstest.MapFS{}
	walkError := fs.WalkDir(sets.Files, ".", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := sets.Files.ReadFile(path)
		if path == "typescript.json" {
			contents = append(contents, ending...)
		}
		edited[path] = &fstest.MapFile{Data: contents}
		return readError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return edited
}
