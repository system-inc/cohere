package tailwind

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// signatureRecordName is the record of Tailwind's signatures on the public theme this port is held to,
// written by tools/generate_signatures; collapse/signature_record.go says what it holds. Which rows it
// digests and which it bounds is this port's classification when it was written, a ratchet, so a class
// whose classification moves fails by name until the record is written again, from the repository root,
// R being any directory whose node_modules holds tailwindcss 4.3.3:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures -resolve-root $R
//
// `-check` beside it writes nothing and fails on a stale record. `-root <root>` prints one root's rows,
// Tailwind's line beside ours wherever they differ, which is how a red digest is read.
const signatureRecordName = "signature_record_public.txt"

// signatureRecordCommand is how a failure says to write the record again.
const signatureRecordCommand = "go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures -resolve-root R"

// readSignatureRecord is the record and this port's measurement of the population it covers: the listed
// classes from BuildClassList less the record's dropped ones, and the targets from canonical_singles_public.
func readSignatureRecord(test *testing.T) (SignatureRecord, *LoadedDesignSystem, SignatureMeasurement) {
	test.Helper()
	text, readError := os.ReadFile(filepath.Join("testdata", signatureRecordName))
	if readError != nil {
		test.Fatalf("read %s: %v", signatureRecordName, readError)
	}
	record, parseError := ParseSignatureRecord(string(text))
	if parseError != nil {
		test.Fatalf("%s: %v", signatureRecordName, parseError)
	}
	var singles canonicalSinglesFixture
	singlesDocument := oracleFixture(test, "canonical_singles_public.json")
	if decodeError := json.Unmarshal(singlesDocument, &singles); decodeError != nil {
		test.Fatalf("decoding canonical_singles_public.json: %v", decodeError)
	}
	targets := make([]string, 0, len(singles.Cases))
	for _, testCase := range singles.Cases {
		targets = append(targets, testCase.ClassName)
	}
	system := oracleSystem(test, record.EntryPoint)
	return record, system, MeasureSignatures(system, targets, record.Dropped)
}

// TestSignatureAgreesWithTailwind holds every signature this port calls exact to upstream's, under the
// plugin's default options and with collapse off, by digest per root, and every class it leaves unknown to a
// bound that admits upstream's properties. A class whose classification moved since the record was written
// fails by name, a regression when it was exact and an improvement to measure when it was unknown.
func TestSignatureAgreesWithTailwind(test *testing.T) {
	test.Parallel()
	record, system, measurement := readSignatureRecord(test)
	compiler := NewSignatureCompiler(system)
	collapsedFeatures := SignatureFeaturesFor(true, true)

	if measurement.ListedCount != record.ListedCount || measurement.TargetCount != record.TargetCount ||
		measurement.SkippedCount != record.SkippedCount {
		test.Errorf("measured %d listed, %d targets and %d skipped, and the record holds %d, %d and %d",
			measurement.ListedCount, measurement.TargetCount, measurement.SkippedCount,
			record.ListedCount, record.TargetCount, record.SkippedCount)
	}
	if len(measurement.UnlistedDropped) > 0 {
		test.Errorf("the record drops classes the class list does not hold: %s",
			strings.Join(measurement.UnlistedDropped, " "))
	}

	// reshaped are roots whose rows no longer line up with the record's.
	var reshaped []string
	// moved are roots whose exact rows digest differently from Tailwind's.
	var moved []string
	// regressions are classes the record measured exact that this port now calls unknown.
	var regressions []string
	// improvements are classes the record holds unknown that this port now answers.
	var improvements []string
	// outOfBound are unknown classes whose bound does not admit upstream's properties.
	var outOfBound []string
	unknownByRoot := map[string]int{}
	exact, unknown := 0, 0
	roots := map[string]bool{}
	for root := range record.Roots {
		roots[root] = true
	}
	for root := range measurement.Rows {
		roots[root] = true
	}
	for _, root := range slices.Sorted(maps.Keys(roots)) {
		recorded := record.Roots[root]
		rows := measurement.Rows[root]
		if len(rows) != len(recorded.Unknown) {
			reshaped = append(reshaped, root+": "+itoa(len(rows))+" classes here, "+itoa(len(recorded.Unknown))+
				" recorded")
			continue
		}
		classificationMoved := false
		for index, row := range rows {
			if row.IsUnknown() {
				unknown++
				unknownByRoot[root]++
			} else {
				exact++
			}
			switch {
			case recorded.Unknown[index] && !row.IsUnknown():
				classificationMoved = true
				improvements = append(improvements, row.ClassName)
			case !recorded.Unknown[index] && row.IsUnknown():
				classificationMoved = true
				regressions = append(regressions, row.ClassName)
			case row.IsUnknown():
				set := record.Sets[recorded.Sets[index]]
				if set == "-" {
					continue
				}
				properties := map[string]bool{}
				for _, property := range strings.Fields(set) {
					properties[property] = true
				}
				if bound := compiler.ClassSignatureBound(row.ClassName, collapsedFeatures); !bound.Admits(properties) {
					outOfBound = append(outOfBound, row.ClassName+": upstream declares ["+set+"], bound "+
						describeBound(bound))
				}
			}
		}
		if !classificationMoved && !recorded.DigestMatches(rows) {
			moved = append(moved, root)
		}
	}

	reportSignatureFailures(test, "roots whose population moved, so their rows no longer line up with the "+
		"record; the class list's own test says how, then write the record again with "+signatureRecordCommand,
		reshaped)
	reportSignatureFailures(test, "classes Go now calls unknown that the record measured exact, a regression "+
		"to fix", regressions)
	reportSignatureFailures(test, "classes Go now calls exact that the record holds unknown, an improvement "+
		"whose hashes have never been compared; measure them by writing the record again with "+
		signatureRecordCommand, improvements)
	reportSignatureFailures(test, "unknown signatures that fall outside their bound, so the bail would miss "+
		"them", outOfBound)
	if len(moved) > 0 {
		lines := make([]string, 0, len(measurement.Rows[moved[0]]))
		for _, row := range measurement.Rows[moved[0]] {
			lines = append(lines, row.Line())
		}
		test.Errorf("%d roots whose signatures called exact disagree with upstream's: %s\n"+
			"print a root's rows beside Tailwind's with %s -root <root>; ours for %s:\n\t%s",
			len(moved), strings.Join(moved[:min(len(moved), 40)], ", "), signatureRecordCommand, moved[0],
			strings.Join(lines, "\n\t"))
	}
	test.Logf("%d classes: %d exact, %d unknown; unknown by root: %s",
		measurement.ListedCount+measurement.TargetCount, exact, unknown, topCounts(unknownByRoot, 25))
}

// reportSignatureFailures fails with the first forty of one kind of failure, one per class root, and how
// many there are.
func reportSignatureFailures(test *testing.T, kind string, messages []string) {
	test.Helper()
	if len(messages) == 0 {
		return
	}
	sort.Strings(messages)
	shown := firstPerRoot(messages)
	if len(shown) > 40 {
		shown = shown[:40]
	}
	test.Errorf("%d %s, starting with:\n  %s", len(messages), kind, strings.Join(shown, "\n  "))
}

// recordedListedProperties is the property set the record holds for each listed class, read through the
// measurement's rows, which line up with the record's root by root. A root whose rows no longer line up fails
// the test, since TestSignatureAgreesWithTailwind names it and nothing here can be read from it.
func recordedListedProperties(
	test *testing.T,
	record SignatureRecord,
	measurement SignatureMeasurement,
) map[string]string {
	test.Helper()
	properties := map[string]string{}
	for root, rows := range measurement.Rows {
		recorded := record.Roots[root]
		if len(rows) != len(recorded.Sets) {
			test.Fatalf("%s holds %d rows here and %d in %s", root, len(rows), len(recorded.Sets), signatureRecordName)
		}
		for index, row := range rows {
			if !row.IsTarget {
				properties[row.ClassName] = record.Sets[recorded.Sets[index]]
			}
		}
	}
	return properties
}

// firstPerRoot keeps the first message for each class root, so a report shows every kind of failure
// rather than forty of the first.
func firstPerRoot(messages []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, message := range messages {
		className, _, _ := strings.Cut(message, " ")
		root := signatureRootOf(strings.TrimSuffix(className, ":"))
		if !seen[root] {
			seen[root] = true
			kept = append(kept, message)
		}
	}
	return kept
}

// describeBound renders a bound for a failure message.
func describeBound(bound SignatureBound) string {
	if bound.Unbounded {
		return "unbounded"
	}
	render := func(set map[string]bool) string {
		names := make([]string, 0, len(set))
		for name := range set {
			names = append(names, name)
		}
		sort.Strings(names)
		return strings.Join(names, " ")
	}
	return "certain [" + render(bound.Certain) + "] maybe [" + render(bound.Maybe) + "]"
}

// signatureRootOf is the part of a class before its last dash-separated value, for grouping a report.
func signatureRootOf(className string) string {
	root := strings.TrimPrefix(className, "-")
	if index := strings.IndexAny(root, "/["); index > 0 {
		root = root[:index]
	}
	if index := strings.LastIndex(root, "-"); index > 0 {
		return root[:index]
	}
	return root
}

// topCounts renders the largest counts of a map, largest first.
func topCounts(counts map[string]int, limit int) string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		if counts[keys[left]] != counts[keys[right]] {
			return counts[keys[left]] > counts[keys[right]]
		}
		return keys[left] < keys[right]
	})
	if len(keys) > limit {
		keys = keys[:limit]
	}
	parts := make([]string, len(keys))
	for index, key := range keys {
		parts[index] = key + " " + itoa(counts[key])
	}
	return strings.Join(parts, ", ")
}
