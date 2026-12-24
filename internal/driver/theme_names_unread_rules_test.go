//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

const (
	themeRowTheme     = "libraries/structure/source/components/lamps/LampTheme.ts"
	themeRowComponent = "libraries/structure/source/components/lamps/Lamp.tsx"
	themeRowLibrary   = "libraries/structure/source/components/lamps/UseLamp.tsx"
	themeRowProject   = "source/Porch.tsx"

	themeRowNames   = "export const LampVariants = ['Amber', 'Dim'] as const;\n"
	themeRowNoNames = "export const LampVariants = Object.freeze(['Amber', 'Dim']);\n"
	themeRowImports = "import { LampVariants } from './LampTheme';\n\n" +
		"export const lampCount = LampVariants.length;\n\n"
	themeRowDeclares = "export declare function Lamp(properties: { variant: string }): JSX.Element;\n"

	themeRowRule       = "structure/boundary-no-project-theme-value"
	themeRowEverySkip  = "⚠ 1 rule skipped every file"
	themeRowNoNamesSay = themeRowRule +
		": skipped on 5 files, Structure's theme files give no names this rule can read"

	// themeRowRules turn off the rules the fixture's declared component meets, so its exit is the theme rule's.
	themeRowRules = `{"rules":{"` + themeRowRule + `":"error","adamic/no-ambient-declarations":"off",` +
		`"structure/consistency-require-matching-file-name":"off",` +
		`"structure/react-component-require-named-export":"off","nexus/consistency-require-type-suffix":"off"}}`
)

// newThemeRowFixture is a small project over a library of one component, whose theme lists two names: the library uses
// one of them, and a name of the project's where usesProjectName says so.
func newThemeRowFixture(test *testing.T, usesProjectName bool) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","moduleDetection":"force","jsx":"preserve","types":[]},`+
		`"include":["source","libraries"]}`)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(themeRowRules))
	fixture.remove("source/a.ts")
	fixture.remove("source/nested")
	inLibrary := "Amber"
	if usesProjectName {
		inLibrary = "Neon"
	}
	fixture.write("source/Jsx.d.ts", "declare namespace JSX {\n    interface Element {\n        key: string;\n"+
		"    }\n}\n")
	fixture.write(themeRowTheme, themeRowNames)
	fixture.write(themeRowComponent, themeRowImports+themeRowDeclares)
	fixture.write(themeRowLibrary, "import { Lamp } from './Lamp';\n\n"+
		"export const Lit = <Lamp variant=\""+inLibrary+"\" />;\n")
	fixture.write(themeRowProject, "import { Lamp } from "+
		"'../libraries/structure/source/components/lamps/Lamp';\n\nexport const Porch = <Lamp variant=\"Neon\" />;\n")
	fixture.commit()
	return fixture
}

// themeRowLines are the lines of output that name the theme rule or the skip mark, without the parts that change from
// run to run.
func themeRowLines(output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "skipped: "+themeRowRule) ||
			strings.Contains(line, "no listener: rule "+themeRowRule) {
			lines = append(lines, strings.TrimSpace(line))
		}
		if strings.Contains(line, themeRowEverySkip) {
			lines = append(lines, themeRowEverySkip)
		}
	}
	return lines
}

// A library's name for the project's own value reports inside the library and nowhere else, and an ordinary run over
// a library whose names are read says nothing more of the rule.
func TestAProjectsThemeNameReportsOnlyInsideTheLibrary(test *testing.T) {
	test.Parallel()
	fixture := newThemeRowFixture(test, true)
	output, exit := fixture.run(true, "--no-fix")
	if count := strings.Count(output, "<Lamp variant=\"Neon\">"); exit == 0 || count != 1 ||
		!strings.Contains(output, themeRowLibrary) {
		test.Fatalf("the library's Neon reported %d times with exit %d, want once and a failed run:\n%s", count, exit,
			output)
	}
	if lines := themeRowLines(output); len(lines) != 0 {
		test.Errorf("a library whose names are read says %q", lines)
	}
}

// The run after the last readable list goes unreadable says so at once, though every other file's findings replay from
// the cache, and so does the run after that, and both say what a run with no cache says. The mark is in the last line
// of an ordinary run too, which doesn't fail.
func TestARunSaysAtOnceThatTheLastThemeListWentUnread(test *testing.T) {
	test.Parallel()
	fixture := newThemeRowFixture(test, false)
	want := "skipped: " + themeRowNoNamesSay
	expect := func(step string, output string, isSaid bool) {
		test.Helper()
		lines := strings.Join(themeRowLines(output), "\n")
		wanted := ""
		if isSaid {
			wanted = want + "\n" + themeRowEverySkip
		}
		if lines != wanted {
			test.Fatalf("%s: the run says %q of the rule, want %q:\n%s", step, lines, wanted, output)
		}
	}
	for range 2 {
		output, _ := fixture.run(true, "--no-fix")
		expect("with names", output, false)
	}

	fixture.write(themeRowTheme, themeRowNoNames)
	output, exit := fixture.run(true, "--no-fix")
	expect("the first run without names", output, true)
	if exit != 0 {
		test.Errorf("a rule that can judge nothing failed the run with exit %d:\n%s", exit, output)
	}
	// An edit elsewhere keeps the run cache from answering whole, so each file's own entry replays its skip.
	fixture.write("source/Other.ts", "export const other = 1;\n")
	fixture.run(true, "--no-fix")
	fixture.write("source/Other.ts", "export const other = 2;\n")
	output, _ = fixture.run(true, "--no-fix")
	if !strings.Contains(output, "files replayed from cache") {
		test.Fatalf("no file replayed, so nothing below is about the cache:\n%s", output)
	}
	want = strings.Replace(want, "5 files", "6 files", 1)
	expect("a replaying run without names", output, true)
	cold, _ := fixture.run(false, "--no-fix")
	expect("a run with no cache", cold, true)

	ordinary, _ := fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-fix", "--no-format", "--no-cache")
	if !strings.Contains(ordinary, themeRowEverySkip) || strings.Contains(ordinary, themeRowRule) {
		test.Errorf("an ordinary run should carry the mark in its last line and leave the rule's name to "+
			"--verbose:\n%s", ordinary)
	}

	fixture.write(themeRowTheme, themeRowNames)
	output, _ = fixture.run(true, "--no-fix")
	expect("the first run with names again", output, false)
}

// A run on one path judges that file by the whole library's names, and says it when there are none.
func TestARunOnOnePathJudgesByTheLibrarysThemeNames(test *testing.T) {
	test.Parallel()
	fixture := newThemeRowFixture(test, true)
	onOnePath := func(path string) string {
		test.Helper()
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, nil, "--verbose", "--no-fix", "--no-format",
			"--no-cache", path)
		return output
	}
	output := onOnePath(themeRowLibrary)
	if !strings.Contains(output, "<Lamp variant=\"Neon\">") {
		test.Fatalf("a run on the library's file alone didn't report its Neon:\n%s", output)
	}
	if lines := themeRowLines(onOnePath(themeRowProject)); len(lines) != 0 {
		test.Fatalf("a run on the project's file alone says %q of a library it can read", lines)
	}
	fixture.write(themeRowTheme, themeRowNoNames)
	for _, path := range []string{themeRowLibrary, themeRowProject} {
		output := onOnePath(path)
		if lines := themeRowLines(output); len(lines) != 2 || !strings.Contains(lines[0], "skipped on 1 file, ") {
			test.Errorf("a run on %s alone says %q, want the skip and the mark:\n%s", path, lines, output)
		}
	}
}

// One unread set, and a library with no theme file, are said by --verbose alone, and a project with no library hears
// nothing.
func TestTheSmallerThemeLossesAreSaidByVerboseAlone(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		write   func(fixture *runCacheFixture)
		said    string
		isNamed bool
	}{
		{"one unread set", func(fixture *runCacheFixture) {
			fixture.write(themeRowTheme, themeRowNoNames+"export const LampSizes = ['Tall'] as const;\n")
		}, "skipped on 1 file, a set of names here isn't a plain list, so its values go unjudged", true},
		{"no theme file", func(fixture *runCacheFixture) {
			fixture.remove(themeRowTheme)
			fixture.write("libraries/structure/source/components/lamps/LampLooks.ts", themeRowNames)
			fixture.write(themeRowComponent, strings.Replace(themeRowImports, "LampTheme", "LampLooks", 1)+
				themeRowDeclares)
		}, "skipped on 3 files, no theme file found in the library", false},
		{"no library", func(fixture *runCacheFixture) { fixture.remove("libraries") }, "", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newThemeRowFixture(test, false)
			row.write(fixture)
			output, _ := fixture.run(false, "--no-fix")
			var want []string
			if row.said != "" {
				want = []string{"skipped: " + themeRowRule + ": " + row.said}
			}
			if lines := themeRowLines(output); strings.Join(lines, "\n") != strings.Join(want, "\n") {
				test.Fatalf("the run says %q, want %q:\n%s", lines, want, output)
			}
			// --coverage names the set, and names none where none is unread.
			detailed, _ := fixture.run(false, "--no-fix", "--coverage")
			if isNamed := strings.Contains(detailed, "names not read: LampVariants"); isNamed != row.isNamed {
				test.Errorf("--coverage names the unread set %t, want %t:\n%s", isNamed, row.isNamed, detailed)
			}
		})
	}
}

// A component that stops importing its theme leaves the rule nothing to judge, and the next run says so on every file
// though all but one of them replay from the cache, the theme's own among them. A component that comes loose beside one
// that holds is noted by --coverage, on its theme's file.
func TestARunSaysAtOnceThatNoComponentImportsItsTheme(test *testing.T) {
	test.Parallel()
	fixture := newThemeRowFixture(test, true)
	output, _ := fixture.run(true, "--no-fix")
	if !strings.Contains(output, "<Lamp variant=\"Neon\">") || len(themeRowLines(output)) != 0 {
		test.Fatalf("the library's Neon wasn't reported before the edit:\n%s", output)
	}
	fixture.write(themeRowComponent, themeRowDeclares)
	want := "skipped: " + themeRowRule + ": skipped on 5 files, no component in the library imports the theme file " +
		"its names are in\n" + themeRowEverySkip
	for _, cached := range []bool{true, true, false} {
		output, _ := fixture.run(cached, "--no-fix")
		if lines := strings.Join(themeRowLines(output), "\n"); lines != want ||
			strings.Contains(output, "<Lamp variant=\"Neon\">") {
			test.Fatalf("a run with its cache %t says %q, want %q and no finding:\n%s", cached, lines, want, output)
		}
	}

	fixture.write("libraries/structure/source/components/shelves/ShelfTheme.ts",
		"export const ShelfSizes = ['Narrow'] as const;\n")
	fixture.write("libraries/structure/source/components/shelves/Shelf.tsx", "import { ShelfSizes } from "+
		"'./ShelfTheme';\n\nexport const shelfCount = ShelfSizes.length;\n\n"+
		"export declare function Shelf(properties: { size: string }): JSX.Element;\n")
	for _, cached := range []bool{true, false} {
		output, _ := fixture.run(cached, "--no-fix", "--coverage")
		if lines := themeRowLines(output); len(lines) != 0 ||
			!strings.Contains(output, "names no component takes: Lamp") ||
			strings.Contains(output, "names no component takes: Shelf") {
			test.Fatalf("a run with its cache %t says %q, want a note on the lamp's theme alone:\n%s", cached, lines,
				output)
		}
	}
}
