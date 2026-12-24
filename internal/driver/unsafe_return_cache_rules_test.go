//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-unsafe-return is quiet only of what strict-void-return reports, so its verdict rests on what another file declares
// the place to want, and on that rule's severity and options and those of the rules it leaves places to in turn. Each
// moves it on a warm run, which says what a cold one does (#gz30c3q). A comment in the file that declares the place
// moves nothing, so the file that hands the function over is replayed.
func TestWhatAnUnsafeReturnRestsOnMovesItsVerdictOnAWarmRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	const (
		unsafe   = "@typescript-eslint/no-unsafe-return"
		voids    = "@typescript-eslint/strict-void-return"
		executor = "no-promise-executor-return"
	)
	settingsWith := func(voidsSetting string, executorSetting string) string {
		return settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], "rules": {"` + unsafe +
			`": "error", "` + voids + `": ` + voidsSetting + `, "` + executor + `": ` + executorSetting + `}}`)
	}
	placeWanting := func(given string, comment string) string {
		return "export const shop = 'corner';\n" + comment +
			"export declare function later(run: () => " + given + "): void;\n"
	}
	fixture.write("source/a.ts", "import { later } from './Shop';\ndeclare const order: any;\n"+
		"later(() => order.price);\n")
	fixture.write("source/c.ts", "declare const parts: any[];\nexport const setup = new Promise(() => parts);\n")
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	fixture.write("source/Shop.ts", placeWanting("void", ""))
	fixture.write("Cohere.ts", settingsWith(`"error"`, `"off"`))
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	for _, step := range []struct {
		name            string
		given           string
		comment         string
		voids, executor string
		wantA, wantC    []string
		// replayed is how many of the four files a warm run replays, empty where a settings file was edited.
		replayed string
	}{
		{"a comment is added", "void", "// Runs later.\n", `"error"`, `"off"`, []string{voids}, []string{voids}, "3"},
		{
			"the place may read it", "void | boolean", "// Runs later.\n", `"error"`, `"off"`,
			[]string{unsafe}, []string{voids}, "",
		},
		{"the place wants nothing", "void", "", `"error"`, `"off"`, []string{voids}, []string{voids}, ""},
		{
			"strict-void-return warns", "void", "", `"warn"`, `"off"`,
			[]string{unsafe, voids}, []string{unsafe, voids}, "",
		},
		{"strict-void-return is off", "void", "", `"off"`, `"off"`, []string{unsafe}, []string{unsafe}, ""},
		{
			"strict-void-return lets any pass", "void", "", `["error", {"allowReturnAny": true}]`, `"off"`,
			[]string{unsafe}, []string{voids}, "",
		},
		{
			"the executor rule speaks", "void", "", `"error"`, `"error"`,
			[]string{voids}, []string{unsafe, executor}, "",
		},
		{"both as they were", "void", "", `"error"`, `"off"`, []string{voids}, []string{voids}, ""},
	} {
		fixture.write("source/Shop.ts", placeWanting(step.given, step.comment))
		fixture.write("Cohere.ts", settingsWith(step.voids, step.executor))
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		found := ruleSettingsCacheFindings(warm)
		if found != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("where %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.name, warmExit, coldExit, found, ruleSettingsCacheFindings(cold))
		}
		if want := `"cached":` + step.replayed + `,`; step.replayed != "" && !strings.Contains(warm, want) {
			test.Errorf("where %s the warm run didn't replay %s files (%s):\n%s", step.name, step.replayed, want, warm)
		}
		for file, want := range map[string][]string{"source/a.ts": step.wantA, "source/c.ts": step.wantC} {
			for _, speaks := range []string{unsafe, voids, executor} {
				reported := slices.ContainsFunc(strings.Split(found, "\n"), func(finding string) bool {
					return strings.Contains(finding, file+`"`) && strings.Contains(finding, `"`+speaks+`"`)
				})
				if reported != slices.Contains(want, speaks) {
					test.Errorf("where %s, %s reported in %s: %t, want %q alone, in\n%s", step.name, speaks, file,
						reported, want, found)
				}
			}
		}
	}
}
