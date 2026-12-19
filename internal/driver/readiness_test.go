package driver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestTheFooterAndTheSummarySayReadiness: the segment ends the footer's line before its gaps, a run that
// could not measure says why, and --json carries the object exactly when the run asked for it.
func TestTheFooterAndTheSummarySayReadiness(test *testing.T) {
	test.Parallel()
	measured := runSummary{Total: 2400 * time.Millisecond, Rules: 480, FilesInScope: 4, FilesChecked: 4,
		Adamic: &readinessSummary{
			Measured:           true,
			Files:              4,
			Ready:              3,
			OptionsMissing:     []string{},
			FailingFilesByRule: map[string]int{},
		}}
	if got, want := footer(
		measured,
		plain,
		footerOptions{},
	), "✓ 💎 2.4s (480 rules • 4 checked) • 75% Adamic-ready (3 of 4)"; got != want {
		test.Errorf("footer\n got %q\nwant %q", got, want)
	}
	bailed := runSummary{Total: 1100 * time.Millisecond, TypeErrors: 4, Adamic: notMeasured("types bailed")}
	if got := footer(
		bailed,
		plain,
		footerOptions{},
	); !strings.HasSuffix(got, " • Adamic readiness not measured: types bailed") {
		test.Errorf("a bailed run's footer does not say readiness went unmeasured: %q", got)
	}
	if got := footer(runSummary{Total: time.Second}, plain, footerOptions{}); strings.Contains(got, "Adamic") {
		test.Errorf("a run that did not lint names readiness in its footer: %q", got)
	}

	// --json carries adamic only under --adamic-readiness (#9tgm3dq), and then always: a run that asked and did
	// not lint says why.
	unasked, encodeError := json.Marshal(summaryAsJson(runSummary{Total: time.Second}))
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	if strings.Contains(string(unasked), `"adamic"`) {
		test.Errorf("a run that did not ask for readiness carries adamic in its summary: %s", unasked)
	}
	asked, encodeError := json.Marshal(summaryAsJson(runSummary{Total: time.Second, AdamicRequested: true}))
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	if !strings.Contains(string(asked), `"adamic":{"measured":false,"reason":"lint did not run"`) {
		test.Errorf("a run that asked and did not lint has no not-measured adamic object in its summary: %s", asked)
	}
}
