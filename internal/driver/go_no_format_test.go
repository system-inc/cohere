//go:build unix

// The replay fixture is built on Unix, its stand-in go a /bin/sh script.

package driver

import (
	"strings"
	"testing"
)

// TestAGoRunWithoutFormattingSaysSo: `--no-format` leaves gofmt out of a Go run, so the run never reads as if its
// formatting was checked (#yy6zrs0). The footer marks formatting not checked, as it marks a cohere-swift or
// TypeScript `--no-format` run, and `--json`'s Go summary carries gaps.formattingNotChecked.
func TestAGoRunWithoutFormattingSaysSo(test *testing.T) {
	test.Parallel()
	fixture := newGoReplayFixture(test)
	plain := fixture.run(false, "--no-fix", "--no-format")
	if !strings.Contains(plain.stdout, "💅 formatting not checked") {
		test.Errorf("the footer does not mark formatting not checked:\n%s%s", plain.stdout, plain.stderr)
	}
	asJson := fixture.run(false, "--no-fix", "--no-format", "--json")
	goSummaries := 0
	for line := range strings.Lines(asJson.stdout) {
		if !strings.HasPrefix(line, `{"kind":"summary"`) || !strings.Contains(line, `"language":"Go"`) {
			continue
		}
		goSummaries++
		if !strings.Contains(line, `"formattingNotChecked":true`) {
			test.Errorf("the Go summary does not mark formatting not checked:\n%s", line)
		}
	}
	if goSummaries != 1 {
		test.Errorf("%d Go summaries, want 1:\n%s%s", goSummaries, asJson.stdout, asJson.stderr)
	}
}
