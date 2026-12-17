package driver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// adamicOptionsOn is a tsconfig with every option Adamic sets.
func adamicOptionsOn() *core.CompilerOptions {
	return &core.CompilerOptions{
		Strict:                     core.TSTrue,
		NoUncheckedIndexedAccess:   core.TSTrue,
		ExactOptionalPropertyTypes: core.TSTrue,
	}
}

// TestReadinessCountsAFileReadyOnlyWhenNothingFailsIt: a file is ready with no set finding and no type
// error, and a file a set rule skipped, or one with no record (never measured), is never ready.
func TestReadinessCountsAFileReadyOnlyWhenNothingFailsIt(test *testing.T) {
	test.Parallel()
	clean := []program.AdamicCount{{Rule: "adamic/single-spread"}, {Rule: "adamic/nominal-class"}}
	records := map[string]*program.AdamicRecord{
		"/ready.ts":     {Counts: clean},
		"/typeError.ts": {Counts: clean},
		"/finding.ts": {
			Counts: []program.AdamicCount{{Rule: "adamic/single-spread", Findings: 2}, {Rule: "adamic/nominal-class"}},
		},
		"/skipped.ts":     {Counts: clean, Skipped: []string{"adamic/nominal-class"}},
		"/replayed.ts":    nil,
		"/alsoFinding.ts": {Counts: []program.AdamicCount{{Rule: "adamic/single-spread", Findings: 1}}},
	}
	summary := measureReadiness(records, map[string]bool{"/typeError.ts": true}, adamicOptionsOn())
	if summary.Files != 6 || summary.Ready != 1 || summary.Unmeasured != 2 {
		test.Errorf(
			"files %d, ready %d, unmeasured %d; want 6, 1 and 2",
			summary.Files,
			summary.Ready,
			summary.Unmeasured,
		)
	}
	if summary.FailingFilesByRule["adamic/single-spread"] != 2 ||
		summary.FailingFilesByRule["adamic/nominal-class"] != 0 {
		test.Errorf("failing files by rule %v, want single-spread 2 and nominal-class none", summary.FailingFilesByRule)
	}
	if got, want := summary.segment(), "16% Adamic-ready (1 of 6; 2 unmeasured)"; got != want {
		test.Errorf("segment %q, want %q", got, want)
	}
}

// TestReadinessNamesTheOptionsAdamicSetsThatTheProjectLacks: measured under weaker options, the segment
// says which, so the share cannot read as Adamic's.
func TestReadinessNamesTheOptionsAdamicSetsThatTheProjectLacks(test *testing.T) {
	test.Parallel()
	records := map[string]*program.AdamicRecord{
		"/a.ts": {Counts: []program.AdamicCount{{Rule: "adamic/single-spread"}}},
	}
	for name, fixture := range map[string]struct {
		options *core.CompilerOptions
		segment string
	}{
		"every option": {adamicOptionsOn(), "100% Adamic-ready (1 of 1)"},
		"strict alone": {
			&core.CompilerOptions{Strict: core.TSTrue},
			"100% Adamic-ready (1 of 1; tsconfig lacks noUncheckedIndexedAccess and exactOptionalPropertyTypes)",
		},
		"strict off": {&core.CompilerOptions{
			Strict:                     core.TSFalse,
			NoUncheckedIndexedAccess:   core.TSTrue,
			ExactOptionalPropertyTypes: core.TSTrue,
		}, "100% Adamic-ready (1 of 1; tsconfig lacks strict)"},
		"one flag off": {&core.CompilerOptions{
			Strict:                     core.TSTrue,
			StrictNullChecks:           core.TSFalse,
			NoUncheckedIndexedAccess:   core.TSTrue,
			ExactOptionalPropertyTypes: core.TSTrue,
		}, "100% Adamic-ready (1 of 1; tsconfig lacks strict)"},
		"none of them": {
			&core.CompilerOptions{Strict: core.TSFalse},
			"100% Adamic-ready (1 of 1; tsconfig lacks strict, noUncheckedIndexedAccess, and exactOptionalPropertyTypes)",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if got := measureReadiness(records, nil, fixture.options).segment(); got != fixture.segment {
				test.Errorf("segment %q, want %q", got, fixture.segment)
			}
		})
	}
}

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

// TestReadinessNamesAnOptionAnyLintingProgramLacks: with runtimes, each file is measured under the program that linted
// it (#zbed9xx), so an option the project's own tsconfig sets and a runtime's lacks is still named as lacking.
func TestReadinessNamesAnOptionAnyLintingProgramLacks(test *testing.T) {
	test.Parallel()
	records := map[string]*program.AdamicRecord{
		"/a.ts": {Counts: []program.AdamicCount{{Rule: "adamic/single-spread"}}},
	}
	runtimeOptions := adamicOptionsOn()
	runtimeOptions.ExactOptionalPropertyTypes = core.TSFalse
	if got, want := measureReadiness(records, nil, adamicOptionsOn(), runtimeOptions).segment(),
		"100% Adamic-ready (1 of 1; tsconfig lacks exactOptionalPropertyTypes)"; got != want {
		test.Errorf("segment %q, want %q", got, want)
	}
}

// TestALintedFileReadsAsReadyOnlyIfEveryProgramMeasuredItReady: a file two runtimes linted keeps the record that reads
// least ready, one unmeasured over one measured, and more findings over fewer.
func TestALintedFileReadsAsReadyOnlyIfEveryProgramMeasuredItReady(test *testing.T) {
	test.Parallel()
	clean := &program.AdamicRecord{Counts: []program.AdamicCount{{Rule: "adamic/single-spread"}}}
	failing := &program.AdamicRecord{Counts: []program.AdamicCount{{Rule: "adamic/single-spread", Findings: 1}}}
	skipped := &program.AdamicRecord{Counts: clean.Counts, Skipped: []string{"adamic/nominal-class"}}
	for name, row := range map[string]struct {
		first, second, want *program.AdamicRecord
	}{
		"clean, then failing":   {clean, failing, failing},
		"failing, then clean":   {failing, clean, failing},
		"clean, then skipped":   {clean, skipped, skipped},
		"skipped, then failing": {skipped, failing, skipped},
	} {
		if got := worseAdamic(row.first, row.second); got != row.want {
			test.Errorf("%s: kept %+v, want %+v", name, got, row.want)
		}
	}
}
