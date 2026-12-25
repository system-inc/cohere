package program

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// The readiness half of the findings cache (#drbrp8c). A run that measures Adamic readiness must never be
// answered by an entry from a run that did not: that file was never measured, and replaying it reads as measured
// and clean. A run that does not measure may use either kind, since measure-only findings never enter Findings.

func adamicFixtureReuse(test *testing.T, entry LintCacheEntry) (*FindingsReuse, cacheKeys) {
	test.Helper()
	key := HashRuleSet([]string{"fixture"})
	keys := cacheKeys{
		contentHash:     entry.ContentHash,
		pure:            entry.Rules,
		typed:           entry.TypedRules,
		typeFingerprint: entry.TypeFingerprint,
	}
	previous := &LintCache{Version: lintCacheVersion, Key: key, Entries: []LintCacheEntry{entry}}
	return NewFindingsReuse(key, previous, PathAnchor{}), keys
}

func adamicFixtureEntry(record *AdamicRecord) LintCacheEntry {
	return LintCacheEntry{
		Path:            "/project/a.ts",
		ContentHash:     HashContent("const a = 1;\n"),
		Rules:           []string{"adamic/single-spread", "no-var"},
		TypedRules:      []string{"adamic/invariant-mutable"},
		TypeFingerprint: sha256.Sum256([]byte("types")),
		Adamic:          record,
	}
}

func TestAReadinessRunMissesAnEntryThatWasNeverMeasured(test *testing.T) {
	test.Parallel()
	reuse, keys := adamicFixtureReuse(test, adamicFixtureEntry(nil))
	reuse.MeasureReadiness()
	if _, hits := reuse.lookup("/project/a.ts", keys, parsedFixture("/project/a.ts", ""), nil); hits.pure {
		test.Fatal(
			"a readiness run replayed an entry recorded without readiness, so an unmeasured file would read as ready",
		)
	}
	if reuse.Replayed() != 0 {
		test.Fatalf("a miss counted as %d replayed files", reuse.Replayed())
	}
}

func TestAReadinessRunReplaysAMeasuredEntry(test *testing.T) {
	test.Parallel()
	record := &AdamicRecord{
		Counts: []AdamicCount{{Rule: "adamic/invariant-mutable", Findings: 2}, {Rule: "adamic/single-spread"}},
	}
	reuse, keys := adamicFixtureReuse(test, adamicFixtureEntry(record))
	reuse.MeasureReadiness()
	entry, hits := reuse.lookup("/project/a.ts", keys, parsedFixture("/project/a.ts", ""), nil)
	if !hits.pure || !hits.typed {
		test.Fatalf("a measured entry under unchanged keys missed: %+v", hits)
	}
	if got := replayedAdamic(entry, hits); !reflect.DeepEqual(got, record) {
		test.Fatalf("replayed %+v, recorded %+v", got, record)
	}
}

// A run that does not measure needs nothing from the record, so either kind of entry answers it.
func TestARunThatDoesNotMeasureReplaysEitherEntry(test *testing.T) {
	test.Parallel()
	for _, record := range []*AdamicRecord{nil, {Counts: []AdamicCount{{Rule: "adamic/single-spread", Findings: 1}}}} {
		reuse, keys := adamicFixtureReuse(test, adamicFixtureEntry(record))
		if _, hits := reuse.lookup("/project/a.ts", keys, parsedFixture("/project/a.ts", ""), nil); !hits.pure {
			test.Fatalf("a run without readiness missed an entry with record %+v", record)
		}
	}
}

// When an imported file's types change, only the type-aware rules run again, and the record is merged rule by
// rule: the pure rules' counts stay, the type-aware rules' counts are this walk's.
func TestARefreshMergesTheReadinessRecordRuleByRule(test *testing.T) {
	test.Parallel()
	old := adamicFixtureEntry(&AdamicRecord{
		Counts: []AdamicCount{
			{Rule: "adamic/invariant-mutable", Findings: 3},
			{Rule: "adamic/single-spread", Findings: 1},
		},
		Skipped: []string{"adamic/invariant-mutable"},
	})
	keys := cacheKeys{
		contentHash:     old.ContentHash,
		pure:            old.Rules,
		typed:           old.TypedRules,
		typeFingerprint: sha256.Sum256([]byte("moved")),
	}
	hits := classHits{pure: true, shaped: true, design: true}
	walked := &AdamicRecord{
		Counts: []AdamicCount{{Rule: "adamic/invariant-mutable"}, {Rule: "adamic/uncacheable", Findings: 4}},
	}

	refreshed, eligible := refreshClasses(old, keys, hits, nil, nil, nil, walked, suppressionTally{})
	if !eligible {
		test.Fatal("a refresh with no fixes was refused")
	}
	want := &AdamicRecord{
		Counts: []AdamicCount{{Rule: "adamic/invariant-mutable"}, {Rule: "adamic/single-spread", Findings: 1}},
	}
	if !reflect.DeepEqual(refreshed.Adamic, want) {
		test.Fatalf(
			"refreshed record %+v, want %+v: the stale type-aware count or skip survived, or the uncacheable rule was stored",
			refreshed.Adamic,
			want,
		)
	}

	if unmeasured, _ := refreshClasses(
		old,
		keys,
		hits,
		nil,
		nil,
		nil,
		nil,
		suppressionTally{},
	); unmeasured.Adamic != nil {
		test.Fatalf("a refresh whose walk measured nothing kept a record, %+v, half of it stale", unmeasured.Adamic)
	}
}

// Only the cacheable rules' part of what the walk measured is recorded: an uncacheable rule runs on every walk,
// so a stored count for it would be counted twice on replay.
func TestARecordedEntryKeepsOnlyTheCacheableRulesReadiness(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(root, "tsconfig.json"),
		[]byte(`{"compilerOptions": {"noEmit": true}}`),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(
		filepath.Join(root, "a.ts"),
		[]byte("export const a = 1;\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := Build(Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	sourceFile := graph.ProjectFiles()[0]
	keys := cacheKeys{contentHash: HashContent(sourceFile.Text()), pure: []string{"adamic/single-spread"}}
	walked := &AdamicRecord{
		Counts:  []AdamicCount{{Rule: "adamic/single-spread", Findings: 1}, {Rule: "adamic/uncacheable", Findings: 4}},
		Skipped: []string{"adamic/uncacheable"},
	}

	entry, eligible := recordableEntry(sourceFile, keys, nil, nil, nil, walked, 0, suppressionTally{})
	if !eligible {
		test.Fatal("a clean file was refused")
	}
	want := &AdamicRecord{Counts: []AdamicCount{{Rule: "adamic/single-spread", Findings: 1}}}
	if !reflect.DeepEqual(entry.Adamic, want) {
		test.Fatalf("recorded %+v, want %+v", entry.Adamic, want)
	}

	if unmeasured, _ := recordableEntry(
		sourceFile,
		keys,
		nil,
		nil,
		nil,
		nil,
		0,
		suppressionTally{},
	); unmeasured.Adamic != nil {
		test.Fatalf("a walk that measured nothing recorded %+v", unmeasured.Adamic)
	}
}

// A finding whose words name a path under the project root is never recorded: an entry holds nothing of where the
// tree sits, so its words would replay in a copy naming the original's files (#cqzwpnc). The root is matched by its
// spelling, by its target, and lowercased as the compiler keys a path on a case-insensitive file system, and a finding
// that names none of them is kept beside it. Where the file system tells case apart, the root in lowercase is another
// folder, which stays where it is when the project is copied, so a finding that names it is kept (#xzj1hpr).
func TestAFindingThatNamesTheRootIsNeverRecorded(test *testing.T) {
	test.Parallel()
	for caseSensitivity, kept := range map[tspath.CaseSensitivity][]string{
		tspath.CaseInsensitive: {"/plain.ts"},
		tspath.CaseSensitive:   {"/keyed.ts", "/plain.ts"},
	} {
		if recorded := recordedOfFindingsNamingTheRoot(test, caseSensitivity); !reflect.DeepEqual(recorded, kept) {
			test.Errorf("case sensitivity %v: recorded %v, want %v", caseSensitivity, recorded, kept)
		}
	}
}

// recordedOfFindingsNamingTheRoot is which files are recorded, by their paths below the root, of those whose finding
// names the root in one of its ways and one whose finding names it in none.
func recordedOfFindingsNamingTheRoot(test *testing.T, caseSensitivity tspath.CaseSensitivity) []string {
	test.Helper()
	root := filepath.Join(test.TempDir(), "Project")
	if makeError := os.Mkdir(root, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	anchor := NewPathAnchorOn(root, caseSensitivity)
	reuse := NewFindingsReuse([sha256.Size]byte{1}, nil, anchor)
	entryNaming := func(path string, words string) LintCacheEntry {
		return LintCacheEntry{
			Path:     path,
			Findings: []LintCacheFinding{{RuleName: "subject/rule", MessageDescription: words}},
		}
	}
	reuse.keep(entryNaming(root+"/spelled.ts", "imports "+root+"/source/other.ts"), groundUnchecked)
	reuse.keep(entryNaming(root+"/resolved.ts", "imports "+anchor.Resolved()+"/source/other.ts"), groundUnchecked)
	reuse.keep(entryNaming(root+"/keyed.ts", "imports "+strings.ToLower(root)+"/source/other.ts"), groundUnchecked)
	// An edit's text is written into the file, and a suggestion's words are printed, so each is held to the same.
	writes := []LintCacheEdit{{Text: "import '" + root + "/source/other.ts';"}}
	for path, finding := range map[string]LintCacheFinding{
		"/fixed.ts":   {Fixes: writes},
		"/offered.ts": {Suggestions: []LintCacheSuggestion{{Edits: writes}}},
		"/worded.ts":  {Suggestions: []LintCacheSuggestion{{MessageDescription: "Import it from " + root}}},
	} {
		reuse.keep(LintCacheEntry{Path: root + path, Findings: []LintCacheFinding{finding}}, groundUnchecked)
	}
	reuse.keep(entryNaming(root+"/plain.ts", "imports ./source/other.ts"), groundUnchecked)
	recorded := []string{}
	for _, entry := range reuse.Recorded().Entries {
		recorded = append(recorded, strings.TrimPrefix(entry.Path, root))
	}
	return recorded
}

// A file whose findings carry more edits than an entry may hold isn't recorded, since a rule that renames gives every
// finding every place the name is written, and the cache grew with the square of them. One within the limit is, and so
// is one whose words alone are long: only edits multiply so.
func TestAFileWithMoreEditsThanAnEntryHoldsIsNotRecorded(test *testing.T) {
	test.Parallel()
	reuse := NewFindingsReuse([sha256.Size]byte{1}, nil, PathAnchor{})
	renames := func(findings int) []LintCacheFinding {
		edits := make([]LintCacheEdit, findings)
		for index := range edits {
			edits[index] = LintCacheEdit{Start: int32(index), End: int32(index), Text: "renamed"}
		}
		renamed := make([]LintCacheFinding, findings)
		for index := range renamed {
			renamed[index] = LintCacheFinding{RuleName: "subject/rule", Fixes: edits}
		}
		return renamed
	}
	offered := renames(800)
	for index := range offered {
		offered[index].Suggestions = []LintCacheSuggestion{{Edits: offered[index].Fixes}}
		offered[index].Fixes = nil
	}
	for path, findings := range map[string][]LintCacheFinding{
		"/few.ts":     renames(50),
		"/many.ts":    renames(800),
		"/offered.ts": offered,
		"/wordy.ts":   {{RuleName: "subject/rule", MessageDescription: strings.Repeat("word ", keptEditsMost)}},
	} {
		reuse.keep(LintCacheEntry{Path: path, Findings: findings}, groundUnchecked)
	}
	recorded := []string{}
	for _, entry := range reuse.Recorded().Entries {
		recorded = append(recorded, entry.Path)
	}
	if want := []string{"/few.ts", "/wordy.ts"}; !reflect.DeepEqual(recorded, want) {
		test.Fatalf("recorded %v, want %v", recorded, want)
	}
}

// A type diagnostic whose words name the project root is never recorded, in its text, its arguments, its chain or its
// related information: the types section holds no root, so its words would replay in a copy naming the original's
// files (#8c76y6j). Words that name no root are kept, and so is the root in lowercase where the file system tells case
// apart, since another folder has that name there (#xzj1hpr).
func TestATypeDiagnosticThatNamesTheRootIsNeverRecorded(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "Project")
	if makeError := os.Mkdir(root, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	folding, telling := NewPathAnchorOn(root, tspath.CaseInsensitive), NewPathAnchorOn(root, tspath.CaseSensitive)
	naming := root + "/source/other.ts"
	const lowercased = "an argument lowercased"
	for _, testCase := range []struct {
		name   string
		stored StoredDiagnostic
		names  bool
	}{
		{
			"plain words",
			StoredDiagnostic{MessageText: "Type 'string' is not assignable", MessageArguments: []string{"x"}},
			false,
		},
		{"its text", StoredDiagnostic{MessageText: "File '" + naming + "' not found."}, true},
		{"an argument", StoredDiagnostic{MessageKey: "k", MessageArguments: []string{naming}}, true},
		{
			lowercased,
			StoredDiagnostic{MessageKey: "k", MessageArguments: []string{strings.ToLower(naming)}},
			true,
		},
		{"its chain", StoredDiagnostic{MessageKey: "k", Chain: []StoredDiagnostic{{MessageText: naming}}}, true},
		{
			"its related information",
			StoredDiagnostic{MessageKey: "k", Related: []StoredDiagnostic{{MessageText: naming}}},
			true,
		},
	} {
		if got := storedNamesRoot(testCase.stored, folding); got != testCase.names {
			test.Errorf("%s: names the root %v, want %v", testCase.name, got, testCase.names)
		}
		wantTelling := testCase.names && testCase.name != lowercased
		if got := storedNamesRoot(testCase.stored, telling); got != wantTelling {
			test.Errorf("%s, where case is told apart: names the root %v, want %v", testCase.name, got, wantTelling)
		}
	}
}

// A TS2876 is never recorded, whether it is the diagnostic or a part of its chain or related information: its path is
// relative to where an import resolves, which a copy's links can move with no spelling of the root in it (#w3e7ns3).
// Another code with plain words replays.
func TestATypeDiagnosticWithAPathRelativeToTheCopyIsNeverRecorded(test *testing.T) {
	test.Parallel()
	anchor := NewPathAnchor(test.TempDir())
	resolvesTo := StoredDiagnostic{Code: 2876, MessageKey: "k", MessageArguments: []string{"./shared/Value.ts"}}
	for _, testCase := range []struct {
		name    string
		stored  StoredDiagnostic
		replays bool
	}{
		{"another code", StoredDiagnostic{Code: 2322, MessageKey: "k", MessageArguments: []string{"string"}}, true},
		{"the diagnostic", resolvesTo, false},
		{"its chain", StoredDiagnostic{Code: 2322, MessageKey: "k", Chain: []StoredDiagnostic{resolvesTo}}, false},
		{
			"its chain's chain",
			StoredDiagnostic{Code: 2322, MessageKey: "k", Chain: []StoredDiagnostic{
				{Code: 2322, MessageKey: "k", Chain: []StoredDiagnostic{resolvesTo}},
			}},
			false,
		},
		{
			"its related information",
			StoredDiagnostic{Code: 2322, MessageKey: "k", Related: []StoredDiagnostic{resolvesTo}},
			false,
		},
	} {
		if got := replaysInACopy(testCase.stored, anchor); got != testCase.replays {
			test.Errorf("%s: replays %v, want %v", testCase.name, got, testCase.replays)
		}
	}
}
