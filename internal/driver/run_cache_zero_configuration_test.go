package driver

import (
	"strings"
	"testing"
)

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
