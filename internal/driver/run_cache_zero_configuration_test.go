package driver

import (
	"regexp"
	"strings"
	"testing"
)

// A project with no settings file records its runs and replays them, and creating one afterward is noticed (#e0tybvv,
// #znqn563). Zero config is a missing settings file, and the run declared the file as an input it read, so recording
// stat'ed a file that was not there and refused the whole record: no zero-config project ever replayed. The file is an
// input by its absence, since creating one changes what runs.
func TestAZeroConfigProjectReplaysAndNoticesASettingsFileCreated(test *testing.T) {
	test.Parallel()
	for _, created := range []struct {
		name     string
		contents string
	}{
		{"Cohere.ts", "import type { CohereConfigurationInterface } from " +
			"'@system-inc/cohere/CohereConfiguration';\n\n" +
			"export default { rules: { 'no-debugger': 'off' } } satisfies CohereConfigurationInterface;\n"},
	} {
		test.Run(created.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.remove("Cohere.ts")
			fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
			fixture.commit()

			// A run over files written this second is not recorded, so the second run records and the third replays.
			fixture.run(true, "--no-fix")
			fixture.run(true, "--no-fix")
			replayed, _ := fixture.run(true, "--no-fix")
			if !isRunCacheReplay(replayed) {
				test.Fatalf("an unchanged zero-config tree did not replay:\n%s", replayed)
			}

			// The settings file turns off a rule the house stack reports here.
			fixture.write(created.name, created.contents)
			warm, warmExit := fixture.run(true, "--no-fix")
			cold, coldExit := fixture.run(false, "--no-fix")
			if isRunCacheReplay(warm) {
				test.Fatalf("a run after %s was created replayed the zero-config run:\n%s", created.name, warm)
			}
			finding := regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*$`)
			findings := func(output string) string { return strings.Join(finding.FindAllString(output, -1), "\n") }
			if findings(cold) == findings(replayed) {
				test.Fatalf(
					"the settings file changed nothing a run reports, so the miss above proves nothing:\n--- zero config\n%s\n--- with settings\n%s",
					replayed,
					cold,
				)
			}
			if findings(warm) != findings(cold) || warmExit != coldExit {
				test.Errorf(
					"after %s was created the run reported other findings than a run with no cache:\n--- warm\n%s\n--- cold\n%s",
					created.name,
					warm,
					cold,
				)
			}
		})
	}
}

// A Cohere.jsonc made beside a recorded run is noticed too (#znqn563): it is no longer read, so the run is refused,
// naming the converter, and a replay of the run before it would print green over the settings it meant.
func TestARecordedRunNoticesACohereJsoncCreated(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.remove("Cohere.ts")
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()

	// A run over files written this second is not recorded, so the second run records and the third replays.
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged zero-config tree did not replay:\n%s", replayed)
	}

	fixture.write("Cohere.jsonc", `{"rules":{"no-debugger":"off"}}`)
	warm, warmExit := fixture.run(true, "--no-fix")
	want := "Cohere.jsonc is no longer read; run `cohere --write-cohere-ts`"
	if isRunCacheReplay(warm) || warmExit == 0 || !strings.Contains(warm, want) {
		test.Fatalf("a run after a Cohere.jsonc was created (exit %d) did not refuse it with %q:\n%s", warmExit, want,
			warm)
	}
}
