package driver

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// A Go project record's files the settings file's ignorePatterns left out are files the project declared not its
// own, so none is a gap and the run reads pass. The run counts them by each entry's kind, as the TypeScript run counts
// the files its ignorePatterns exclude, and `--json` carries the count (#en9z6vh).
func TestAGoRunCountsTheFilesItsIgnorePatternsLeftOutByKind(test *testing.T) {
	test.Parallel()
	lines := contractFixture(test, "GoClean.jsonl")
	for index, line := range lines {
		if strings.HasPrefix(line, `{"kind":"project"`) {
			lines[index] = projectRecordAt(test, line, "/project", []excludedFile{
				{file: "/project/vendored/a.go", reason: project.IgnoredReason(settings_file.IgnoreKindThirdParty)},
				{file: "/project/vendored/b.go", reason: project.IgnoredReason(settings_file.IgnoreKindThirdParty)},
				{file: "/project/models.go", reason: project.IgnoredReason(settings_file.IgnoreKindGenerated)},
				{file: "/project/old.go", reason: project.IgnoredReason("")},
			})
		}
	}
	output, summary := renderGoStreamOwn(test, outputJson, lines)
	want := map[string]int{"ThirdParty": 2, "Generated": 1, "none": 1}
	if !maps.Equal(summary.ExcludedByIgnorePatterns, want) {
		test.Errorf("the summary counts %v, want %v", summary.ExcludedByIgnorePatterns, want)
	}
	if len(summary.Gaps.Unchecked) != 0 {
		test.Errorf("a file the project declared not its own was a gap: %v", summary.Gaps.Unchecked)
	}
	var decoded struct {
		Verdict                  string         `json:"verdict"`
		ExcludedByIgnorePatterns map[string]int `json:"excludedByIgnorePatterns"`
	}
	if decodeError := json.Unmarshal([]byte(summaryJsonOf(test, output)), &decoded); decodeError != nil {
		test.Fatal(decodeError)
	}
	if decoded.Verdict != "pass" || !maps.Equal(decoded.ExcludedByIgnorePatterns, want) {
		test.Errorf("under --json the verdict is %q and the count %v, want pass and %v", decoded.Verdict,
			decoded.ExcludedByIgnorePatterns, want)
	}
}

// Every reason the census writes for a file the ignorePatterns left out, one for each kind an entry may name and one
// for an entry naming none, is one a Go run expects, so none can read as a gap.
func TestAGoRunExpectsEveryIgnoredReason(test *testing.T) {
	test.Parallel()
	language := goLanguage("module")
	for _, reason := range project.IgnoredReasons() {
		if !language.expectsExcluded(reason) {
			test.Errorf("a Go run reads %q as a gap", reason)
		}
	}
}
