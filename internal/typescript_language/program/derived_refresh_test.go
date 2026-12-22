package program_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// moodRule is a derived rule that does what its marker file says: a marker holding `report` has it report and note
// every variable, `quiet` only note it, `decline` listen to nothing, and `panic` have no fingerprint. readsTypes puts
// the types its file sees beside its fingerprint.
func moodRule(name string, marker string, readsTypes bool) rule.Rule[rule.NoOptions] {
	mood := func(program rule.Program) string {
		for _, sourceFile := range program.SourceFiles() {
			if filepath.Base(sourceFile.FileName().AsString()) == marker {
				return strings.TrimSpace(sourceFile.Text())
			}
		}
		return ""
	}
	return rule.Rule[rule.NoOptions]{
		Name:             name,
		NeedsTypeChecker: readsTypes,
		ProgramReads:     rule.ReadsOtherFiles,
		ProgramFingerprint: func(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
			said := mood(program)
			if strings.Contains(said, "panic") {
				panic("the marker says to have no fingerprint")
			}
			return sha256.Sum256([]byte(said))
		},
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			said := mood(ruleContext.Program)
			if strings.Contains(said, "decline") {
				return nil
			}
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				if readsTypes {
					said = mood(ruleContext.Program) + " of type " +
						ruleContext.TypeChecker.TypeToString(ruleContext.TypeChecker.GetTypeAtLocation(node))
				}
				ruleContext.Note("saw " + said)
				if strings.Contains(said, "report") {
					ruleContext.ReportNode(node, rule.Message{Id: "mood", Description: name + " says " + said})
				}
			}}
		},
	}
}

// moods is a project of two rules' markers and the files they judge, some of whose findings directives withhold.
func moods() map[string]string {
	return map[string]string{
		"tsconfig.json": minimalConfiguration,
		"red.ts":        "export {}; // quiet\n",
		"blue.ts":       "export {}; // quiet\n",
		"typed.ts":      "export const typed = 1 as number;\n",
		"a.ts": "// eslint-disable-next-line test-red, test-blue -- both\nexport const a = 1;\nexport const b = 2;\n" +
			"// eslint-disable-next-line test-red -- red alone\nexport const c = 3;\n",
		"b.ts": "import { typed } from \"./typed\";\nexport const e = typed;\n",
	}
}

// moodWalks walks the project at root with a red rule and a blue one, over what the walk before recorded when cached,
// and says everything a walk answers with: findings, notes, readiness and what directives withheld.
type moodWalks struct {
	root     string
	recorded *program.LintCache
}

func (walks *moodWalks) walk(test *testing.T, cached bool) (string, program.Result) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(walks.root, "tsconfig.json"),
		CurrentDirectory:      walks.root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.Readiness = &program.Readiness{Options: map[string][]json.RawMessage{"test-red": nil, "test-blue": nil}}
	var reuse *program.FindingsReuse
	if cached {
		reuse = program.NewFindingsReuse(program.HashRuleSet([]string{"moods"}), walks.recorded, program.PathAnchor{})
		reuse.MeasureReadiness()
		graph.FindingsReuse = reuse
	}
	entries := rule_testing.EntriesOf(
		test, moodRule("test-red", "red.ts", false), moodRule("test-blue", "blue.ts", true),
	)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), entries)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if cached {
		walks.recorded = roundTripLintCache(test, reuse.Recorded())
	}
	adamic, marshalError := json.Marshal(result.Adamic)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return fmt.Sprintf("findings %v\nnotes %v\nreadiness %s\nlistening %v\nreporting %v\nwithheld %d, unused %d",
		diagnosticKeys(result.Diagnostics), result.Notes, adamic, result.Coverage.RulesListening,
		result.Coverage.RulesReporting, result.Coverage.Suppressed, result.Coverage.UnusedSuppressions), result
}

// A refresh in which one derived rule replays and another runs again keeps each one's findings, notes, readiness and
// what a directive withheld of it, all as a walk with no cache has them, and records them so the next refresh can. The
// steps take each rule through every mood beside every mood of the other, and move a type that only the blue rule
// reads.
func TestAPartialRefreshKeepsEverythingOfEachDerivedRule(test *testing.T) {
	test.Parallel()
	walks := &moodWalks{root: writeProject(test, moods())}
	walks.walk(test, true)
	write := func(name string, text string) {
		test.Helper()
		if writeError := os.WriteFile(filepath.Join(walks.root, name), []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	partial, seen := 0, map[string]bool{}
	step := func(name string) {
		test.Helper()
		warm, result := walks.walk(test, true)
		cold, _ := walks.walk(test, false)
		if warm != cold {
			test.Fatalf("%s: the refresh differs from an uncached walk\n--- warm\n%s\n--- cold\n%s", name, warm, cold)
		}
		if result.DerivedRerun > 0 && result.FilesReplayed > 0 {
			partial++
		}
		seen[cold] = true
	}
	allMoods := []string{"report", "decline", "panic report", "report again", "quiet"}
	for _, red := range allMoods {
		write("red.ts", "export {}; // "+red+"\n")
		step("red " + red)
		for _, blue := range allMoods {
			write("blue.ts", "export {}; // "+blue+"\n")
			step("red " + red + ", blue " + blue)
		}
	}
	write("blue.ts", "export {}; // report\n")
	step("blue report")
	write("typed.ts", "export const typed = \"1\" as string;\n")
	step("a type the blue rule reads")
	if partial < 20 || len(seen) < 15 {
		test.Fatalf("%d steps refreshed part of a file and %d answers were distinct, so this proves little", partial,
			len(seen))
	}
}

// An entry with fewer fingerprints than derived rules, which no walk writes, replays none of them.
func TestAnEntryShortOfAFingerprintReplaysNoDerivedRule(test *testing.T) {
	test.Parallel()
	walks := &moodWalks{root: writeProject(test, moods())}
	if writeError := os.WriteFile(
		filepath.Join(walks.root, "red.ts"), []byte("export {}; // report\n"), 0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	walks.walk(test, true)
	short := 0
	for index, entry := range walks.recorded.Entries {
		if len(entry.DerivedFingerprints) == 2 {
			walks.recorded.Entries[index].DerivedFingerprints = entry.DerivedFingerprints[:1]
			short++
		}
	}
	warm, result := walks.walk(test, true)
	cold, _ := walks.walk(test, false)
	if warm != cold {
		test.Errorf("over a short entry the walk differs from an uncached one\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
	if short == 0 || result.DerivedRerun != short {
		test.Errorf("%d files ran a derived rule again, want each of the %d with a short entry",
			result.DerivedRerun, short)
	}
}

// Files under one set of rules and options share their derived fingerprints, so a table holds the list once however
// many files there are.
func TestATableHoldsAListOfDerivedFingerprintsOnce(test *testing.T) {
	test.Parallel()
	sizeWith := func(fingerprints int) int64 {
		names, keys := make([]string, fingerprints), make([][sha256.Size]byte, fingerprints)
		for index := range names {
			names[index] = fmt.Sprintf("rule-%d", index)
			keys[index] = sha256.Sum256([]byte(names[index]))
		}
		table := program.NewCacheTable()
		table.Findings = &program.LintCache{}
		for file := range 1000 {
			table.Findings.Entries = append(table.Findings.Entries, program.LintCacheEntry{
				Path: fmt.Sprintf("file-%d.ts", file), DerivedRules: names, DerivedFingerprints: keys,
			})
		}
		directory := test.TempDir()
		sections := program.CacheTableSections{Findings: true}
		if writeError := program.WriteCacheTable(
			directory, table, testIdentity, sections, program.PathAnchor{},
		); writeError != nil {
			test.Fatal(writeError)
		}
		read, readError := program.ReadCacheTable(directory, testIdentity, sections, program.PathAnchor{})
		if readError != nil {
			test.Fatal(readError)
		}
		if last := read.Findings.Entries[999]; !reflect.DeepEqual(last.DerivedFingerprints, keys) {
			test.Fatalf("the last entry's fingerprints did not survive: %d of them", len(last.DerivedFingerprints))
		}
		information, statError := os.Stat(filepath.Join(directory, "findings.gob"))
		if statError != nil {
			test.Fatal(statError)
		}
		return information.Size()
	}
	if one, many := sizeWith(1), sizeWith(45); many-one > 45*200 {
		test.Errorf("1,000 entries of 45 fingerprints take %d bytes more than of one, so the list is not shared",
			many-one)
	}
}

// Two files' lists of derived fingerprints that agree at both ends and differ between are kept apart, since a file
// that read back another's keys would replay findings its own rules no longer stand by.
func TestATableKeepsListsOfDerivedFingerprintsThatDifferInTheMiddleApart(test *testing.T) {
	test.Parallel()
	names := []string{"rule-0", "rule-1", "rule-2", "rule-3", "rule-4"}
	keysWithMiddle := func(middle string) [][sha256.Size]byte {
		keys := make([][sha256.Size]byte, len(names))
		for index, name := range names {
			keys[index] = sha256.Sum256([]byte(name))
		}
		keys[2] = sha256.Sum256([]byte(middle))
		return keys
	}
	written := map[string][][sha256.Size]byte{"one.ts": keysWithMiddle("one"), "other.ts": keysWithMiddle("other")}
	table := program.NewCacheTable()
	table.Findings = &program.LintCache{}
	for _, path := range slices.Sorted(maps.Keys(written)) {
		table.Findings.Entries = append(table.Findings.Entries, program.LintCacheEntry{
			Path: path, DerivedRules: names, DerivedFingerprints: written[path],
		})
	}
	directory := test.TempDir()
	sections := program.CacheTableSections{Findings: true}
	if writeError := program.WriteCacheTable(
		directory, table, testIdentity, sections, program.PathAnchor{},
	); writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := program.ReadCacheTable(directory, testIdentity, sections, program.PathAnchor{})
	if readError != nil {
		test.Fatal(readError)
	}
	if len(read.Findings.Entries) != len(written) {
		test.Fatalf("read back %d entries, want %d", len(read.Findings.Entries), len(written))
	}
	for _, entry := range read.Findings.Entries {
		if !slices.Equal(entry.DerivedFingerprints, written[entry.Path]) {
			test.Errorf("%s read back another file's fingerprints", entry.Path)
		}
	}
}
