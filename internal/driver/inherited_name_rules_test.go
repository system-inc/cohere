//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// What a member is told rests on what its class's base has, in another file. A base that gains the name moves the words
// on a warm run, the class's own file unchanged, and one that loses it moves them back. A comment in the base's file
// moves nothing, so the class's file is replayed.
func TestABaseThatGainsTheNameMovesWhatAMemberIsToldOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const shelf = "export const shop = 'corner';\n"
	const free = `Use \"fetchUrl\"`
	const taken = `Its class extends \"Shelf\", which already has a \"fetchUrl\"`
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"extends": ["cohere:typescript"], "rules": {"nexus/consistency-no-uppercase-initialism": "error"}}`))
	fixture.write("source/a.ts", "import { Shelf } from './Shelf';\nexport class Book extends Shelf {\n"+
		"    fetchURL(): void {}\n}\n")
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("source/Shelf.ts", shelf+"export class Shelf {}\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	for _, step := range []struct {
		name string
		base string
		want string
		not  string
		// isReplayed is whether the warm run replays every file but the base's.
		isReplayed bool
	}{
		{"the base gains a comment", shelf + "// Holds books.\nexport class Shelf {}\n", free, taken, true},
		{"the base gains the name", shelf + "export class Shelf {\n    fetchUrl(): void {}\n}\n", taken, free, false},
		{"the base loses it", shelf + "export class Shelf {}\n", free, taken, false},
	} {
		fixture.write("source/Shelf.ts", step.base)
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("where %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.name, warmExit, coldExit, warm, cold)
		}
		if !strings.Contains(warm, step.want) || strings.Contains(warm, step.not) {
			test.Errorf("where %s the warm run doesn't say %s:\n%s", step.name, step.want, warm)
		}
		if step.isReplayed && !strings.Contains(warm, `"cached":2,`) {
			test.Errorf("where %s the warm run judged more than the base's file again:\n%s", step.name, warm)
		}
	}
}
