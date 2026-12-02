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
// written by tools/generate_signatures; collapse/signature_record.go says what it holds. Which classes it
// compares and which it bounds is this port's classification when it was written, a ratchet, so a class
// whose classification moves fails by name until the record is written again, from the repository root,
// R being any directory whose node_modules holds tailwindcss 4.3.3:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures -resolve-root $R
//
// `-check` beside it writes nothing and fails on a stale record.
const signatureRecordName = "signature_record_public.txt"

// signatureRecordCommand is how a failure says to write the record again.
const signatureRecordCommand = "go run ./internal/typescript_language/rules/tailwind/tools/generate_signatures -resolve-root R"

// shownSignatureDisagreements is how many disagreeing classes a failure prints in full, Tailwind's
// signature beside this port's.
const shownSignatureDisagreements = 5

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

// TestSignatureAgreesWithTailwind holds every kept signature this port calls exact to the text of
// upstream's, under the plugin's default options and with collapse off, and every kept class it leaves
// unknown to a bound that admits upstream's properties. A class of the population whose classification
// moved since the record was written fails by name, a regression when it was exact and an improvement to
// measure when it was unknown.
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

	recordedUnknown := map[string]bool{}
	for _, className := range record.Unknown() {
		recordedUnknown[className] = true
	}
	measured := map[string]bool{}
	// regressions are classes the record holds exact that this port now calls unknown.
	var regressions []string
	// improvements are classes the record holds unknown that this port now answers.
	var improvements []string
	// disagreeing are kept classes this port answers differently from Tailwind, in name order.
	var disagreeing []SignatureRow
	// outOfBound are kept unknown classes whose bound does not admit upstream's properties.
	var outOfBound []string
	unknownByRoot := map[string]int{}
	exact, unknown, compared := 0, 0, 0
	for _, root := range slices.Sorted(maps.Keys(measurement.Rows)) {
		for _, row := range measurement.Rows[root] {
			measured[row.ClassName] = true
			if row.IsUnknown() {
				unknown++
				unknownByRoot[root]++
			} else {
				exact++
			}
			switch {
			case recordedUnknown[row.ClassName] && !row.IsUnknown():
				improvements = append(improvements, row.ClassName)
				continue
			case !recordedUnknown[row.ClassName] && row.IsUnknown():
				regressions = append(regressions, row.ClassName)
				continue
			case !recordedUnknown[row.ClassName] && row.Uncollapsed.State == SignatureUnknown:
				// The record's classification is the collapsed side's, and every class it holds exact was
				// exact with collapse off too, so losing that side is a regression the comparison below,
				// which passes a side this port cannot compile, would not see.
				regressions = append(regressions, row.ClassName+" with collapse off")
				continue
			}
			tailwind, kept := record.Signatures[row.ClassName]
			if !kept {
				continue
			}
			compared++
			if !row.Agrees(tailwind) {
				disagreeing = append(disagreeing, row)
			}
			properties := TailwindProperties(tailwind.Collapsed)
			if !row.IsUnknown() || properties == "-" {
				continue
			}
			if bound := compiler.ClassSignatureBound(row.ClassName, collapsedFeatures); !bound.Admits(
				propertySet(properties)) {
				outOfBound = append(outOfBound, row.ClassName+": upstream declares ["+properties+"], bound "+
					describeBound(bound))
			}
		}
	}
	// unmeasured are recorded classes the population no longer holds.
	var unmeasured []string
	for _, className := range slices.Concat(record.Unknown(), slices.Collect(maps.Keys(record.Signatures))) {
		if !measured[className] {
			unmeasured = append(unmeasured, className)
		}
	}

	reportSignatureFailures(test, "recorded classes the population no longer holds; the class list's own "+
		"test says how, then write the record again with "+signatureRecordCommand, slices.Compact(
		slices.Sorted(slices.Values(unmeasured))))
	reportSignatureFailures(test, "classes Go now calls unknown that the record measured exact, a regression "+
		"to fix", regressions)
	reportSignatureFailures(test, "classes Go now calls exact that the record holds unknown, an improvement "+
		"whose signatures have never been compared; measure them by writing the record again with "+
		signatureRecordCommand, improvements)
	reportSignatureFailures(test, "unknown signatures that fall outside their bound, so the bail would miss "+
		"them", outOfBound)
	if len(disagreeing) > 0 {
		test.Errorf("%d classes whose signatures called exact disagree with upstream's, starting with:\n%s",
			len(disagreeing), describeSignatureDisagreements(disagreeing, record.Signatures))
	}
	test.Logf("%d classes: %d exact, %d unknown, %d kept and compared; unknown by root: %s",
		measurement.ListedCount+measurement.TargetCount, exact, unknown, compared, topCounts(unknownByRoot, 25))
}

// describeSignatureDisagreements prints the first few disagreeing classes whole, each side Tailwind's
// signature above this port's, then the name of one class per root of the rest.
func describeSignatureDisagreements(rows []SignatureRow, signatures map[string]TailwindSignature) string {
	var printed strings.Builder
	var names []string
	for _, row := range rows {
		names = append(names, row.ClassName)
	}
	for _, row := range rows[:min(len(rows), shownSignatureDisagreements)] {
		tailwind := signatures[row.ClassName]
		sides := []struct {
			name     string
			ours     SignatureSide
			upstream string
		}{
			{"collapse on", row.Collapsed, tailwind.Collapsed},
			{"collapse off", row.Uncollapsed, tailwind.Uncollapsed},
		}
		for _, side := range sides {
			if side.ours.Agrees(side.upstream) {
				continue
			}
			printed.WriteString("  " + row.ClassName + ", " + side.name + "\n")
			printed.WriteString("    Tailwind:\n" + indentSignature(printedTailwindSignature(side.upstream)))
			printed.WriteString("    Go:\n" + indentSignature(side.ours.Printed()))
		}
	}
	if len(rows) > shownSignatureDisagreements {
		shown := firstPerRoot(names[shownSignatureDisagreements:])
		printed.WriteString("  and in other roots: " + strings.Join(shown[:min(len(shown), 40)], " ") + "\n")
	}
	return printed.String()
}

// indentSignature indents each line of a printed signature under its label.
func indentSignature(signature string) string {
	var printed strings.Builder
	for line := range strings.SplitSeq(strings.TrimSuffix(signature, "\n"), "\n") {
		printed.WriteString("      " + line + "\n")
	}
	return printed.String()
}

// propertySet is a space-joined property list as a set.
func propertySet(properties string) map[string]bool {
	set := map[string]bool{}
	for _, property := range strings.Fields(properties) {
		set[property] = true
	}
	return set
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

// recordedListedProperties is the property set of each kept listed class, read off Tailwind's collapsed
// signature as the record holds it, `-` for a class that compiles to nothing.
func recordedListedProperties(record SignatureRecord, measurement SignatureMeasurement) map[string]string {
	properties := map[string]string{}
	for _, rows := range measurement.Rows {
		for _, row := range rows {
			tailwind, kept := record.Signatures[row.ClassName]
			if kept && !row.IsTarget {
				properties[row.ClassName] = TailwindProperties(tailwind.Collapsed)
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
