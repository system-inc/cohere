package driver

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// countRead waits for everything begun ahead and is how many submodules' settings were read.
func (ahead *nestedSettingsAhead) countRead() int {
	if ahead == nil {
		return 0
	}
	<-ahead.listed
	count := 0
	for _, reading := range ahead.settings {
		<-reading.done
		if reading.configuration != nil {
			count++
		}
	}
	return count
}

// What is read ahead of a submodule's settings is what would be read where they are met: the same configuration of one
// whose settings name their sets, the same refusal of one that can't be read. One whose sets come from the program's
// files is left to be read there, and so is a repository no submodule declares.
func TestSubmoduleSettingsReadAheadAreThoseReadWhereMet(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	declared := func(name string) string {
		return "[submodule \"" + name + "\"]\n\tpath = " + name + "\n\turl = ../" + name + "\n"
	}
	named := settings_fixture.CohereTypeScript(`{"extends":["cohere:typescript"],"rules":{"max-lines":"error"}}`)
	writeTree(test, root, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gitmodules":           declared("named") + declared("broken") + declared("detected"),
		"named/.git":            "gitdir: ../.git/modules/named\n",
		"named/Cohere.ts":       named,
		"named/.gitmodules":     declared("inner"),
		"named/inner/.git":      "gitdir: ../../.git/modules/named/modules/inner\n",
		"named/inner/Cohere.ts": named,
		"broken/.git":           "gitdir: ../.git/modules/broken\n",
		// A severity nobody has, which only a run that lints reads.
		"broken/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":["cohere:typescript"],"rules":{"max-lines":"loud"}}`),
		"detected/.git":   "gitdir: ../.git/modules/detected\n",
		"clone/.git/HEAD": "ref: refs/heads/main\n",
		"clone/Cohere.ts": named,
	})
	invocation := isolatedInvocation()
	startNestedSettingsAhead(invocation, projectLocation{Root: root})
	for name, isWanted := range map[string]bool{
		"named": true, "named/inner": true, "broken": true, "detected": false, "clone": false,
	} {
		directory := filepath.Join(root, filepath.FromSlash(name))
		location := projectLocation{
			Root: directory, LintConfigurationFileName: settings_file.PathIn(directory), EnclosingRoot: root,
		}
		ahead, aheadError, isRead := invocation.nestedSettingsAhead.take(location)
		if isRead != isWanted {
			test.Errorf("%s is read ahead: %t, want %t", name, isRead, isWanted)
		}
		if !isRead {
			continue
		}
		met, metError := loadNamedNestedConfiguration(location)
		if (aheadError == nil) != (metError == nil) || metError != nil && aheadError.Error() != metError.Error() {
			test.Errorf("%s read ahead says %v, and where it's met %v", name, aheadError, metError)
		}
		if isBroken := name == "broken"; isBroken != (metError != nil) {
			test.Fatalf("%s is refused with %v, so this proves nothing of it", name, metError)
		}
		if metError != nil {
			continue
		}
		file := filepath.Join(directory, "File.ts")
		if rules := met.Resolve(file).Rules; len(rules) == 0 || !reflect.DeepEqual(ahead.Resolve(file).Rules, rules) {
			test.Errorf("%s read ahead judges a file by other settings", name)
		}
	}
	var none *nestedSettingsAhead
	if _, noneError, isRead := none.take(projectLocation{}); isRead || noneError != nil {
		test.Errorf("a run that read nothing ahead answers: %t, %v", isRead, noneError)
	}
}
