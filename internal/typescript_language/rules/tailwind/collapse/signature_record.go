// The record TestSignatureAgreesWithTailwind holds the signature port to: Tailwind's own signatures, by
// digest per root rather than copied (#1mcvp3r), written by tools/generate_signatures and read by the test.
//
// The copy it replaced held a line per class, 24,739 of them in 2.4 MB, and every assertion on them is one of
// two. A class this port compiles exactly must hash as Tailwind's does, which a digest over a root's lines
// answers as well as the lines do. A class it cannot compile must have Tailwind's property set inside its
// bound, which needs the set, so each row's set is kept as an index into one shared table.
//
// # A ratchet on the port's classification
//
// Which rows are digested and which are bounded is this port's own answer, exact or unknown, when the record
// was written: Tailwind cannot say which classes Go compiles. So the record holds where each root's unknown
// rows fall, and a class whose answer moves fails by name until the record is written again. A class that
// was exact and is now unknown is a regression to fix. A class that was unknown and is now exact is an
// improvement whose hash has never been compared, which is why it needs Tailwind to measure it.
//
// # What is generated rather than recorded
//
// No class is copied when it can be derived. The listed population is upstream's precomputed lookup:
// BuildClassList, each class also with every modifier it is offered that is not a number, less the classes
// upstream leaves out. Those are recorded by name, because upstream drops a `-x-0` whose signature equals
// `x-0`'s, and this port cannot compare two signatures it cannot compute, which on rotate, skew and space it
// cannot. The targets are the classes of canonical_singles_public that the listed population lacks.
package tailwind

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// SignatureRecord is one theme's record.
type SignatureRecord struct {
	TailwindVersion string
	EntryPoint      string
	ListedCount     int
	TargetCount     int
	SkippedCount    int
	// Dropped are the classes the expanded class list holds and upstream's lookup does not, sorted.
	Dropped []string
	// Sets are every property set a row declares, sorted, each space-joined.
	Sets []string
	// Roots are each root's rows, by root.
	Roots map[string]SignatureRecordRoot
}

// NewSignatureRecord writes the record for a measurement from Tailwind's answers, failing for a row
// Tailwind did not answer.
func NewSignatureRecord(
	measurement SignatureMeasurement,
	tailwind map[string]TailwindSignature,
	tailwindVersion string,
	entryPoint string,
	dropped []string,
) (SignatureRecord, error) {
	record := SignatureRecord{
		TailwindVersion: tailwindVersion,
		EntryPoint:      entryPoint,
		ListedCount:     measurement.ListedCount,
		TargetCount:     measurement.TargetCount,
		SkippedCount:    measurement.SkippedCount,
		Dropped:         slices.Sorted(slices.Values(dropped)),
		Roots:           map[string]SignatureRecordRoot{},
	}
	setIndex := map[string]int{}
	for _, rows := range measurement.Rows {
		for _, row := range rows {
			answer, answered := tailwind[row.ClassName]
			if !answered {
				return SignatureRecord{}, fmt.Errorf("no signature from Tailwind for %s", row.ClassName)
			}
			setIndex[answer.Properties] = 0
		}
	}
	record.Sets = slices.Sorted(maps.Keys(setIndex))
	for index, set := range record.Sets {
		setIndex[set] = index
	}
	for root, rows := range measurement.Rows {
		recorded := SignatureRecordRoot{}
		var lines []string
		for _, row := range rows {
			recorded.Unknown = append(recorded.Unknown, row.IsUnknown())
			recorded.Sets = append(recorded.Sets, setIndex[tailwind[row.ClassName].Properties])
			if !row.IsUnknown() {
				lines = append(lines, row.TailwindLine(tailwind[row.ClassName]))
			}
		}
		recorded.Digest = signatureRecordDigest(lines)
		record.Roots[root] = recorded
	}
	return record, nil
}

// signatureRecordHeader is the record's explanation of itself, printed under its first line so the file
// says what it is to someone who opens it rather than the test.
const signatureRecordHeader = "# Tailwind's signatures for the classes the signature port is held to,\n" +
	"# by root (#1mcvp3r). Which rows are digested (e) and which bounded (u) is the Go port's\n" +
	"# classification when this was written, a ratchet: a class whose classification moves fails until\n" +
	"# tools/generate_signatures writes this again. A root's line is its digest, its rows' places, and\n" +
	"# each row's property set by index.\n"

// droppedLineWidth is about how wide a line of dropped classes is printed.
const droppedLineWidth = 100

// Format prints the record: a header, the counts, the dropped classes, the set table, then a line per
// root, sorted, of the root, its digest, its places and its sets.
//
// Places are run-length encoded, `e` for a digested row and `u` for a bounded one, so `e12u3` is twelve
// digested rows and then three bounded. Sets are indices into the table, with `*n` for a run, so `4*12,7` is
// set 4 for twelve rows and then set 7.
func (record SignatureRecord) Format() string {
	var printed strings.Builder
	printed.WriteString("# tailwind " + record.TailwindVersion + " entry " + record.EntryPoint + "\n")
	printed.WriteString(signatureRecordHeader)
	fmt.Fprintf(&printed, "# listed %d targets %d skipped %d\n", record.ListedCount, record.TargetCount,
		record.SkippedCount)
	line := ""
	for _, className := range record.Dropped {
		if line != "" && len(line)+1+len(className) > droppedLineWidth {
			printed.WriteString("# dropped " + line + "\n")
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += className
	}
	if line != "" {
		printed.WriteString("# dropped " + line + "\n")
	}
	for index, set := range record.Sets {
		printed.WriteString("# set " + strconv.Itoa(index) + " " + set + "\n")
	}
	for _, root := range slices.Sorted(maps.Keys(record.Roots)) {
		recorded := record.Roots[root]
		printed.WriteString(root + "\t" + recorded.Digest + "\t" + formatPlaces(recorded.Unknown) + "\t" +
			formatSets(recorded.Sets) + "\n")
	}
	return printed.String()
}

// formatPlaces run-length encodes which rows are unknown.
func formatPlaces(unknown []bool) string {
	var printed strings.Builder
	for index := 0; index < len(unknown); {
		end := index
		for end < len(unknown) && unknown[end] == unknown[index] {
			end++
		}
		if unknown[index] {
			printed.WriteString("u")
		} else {
			printed.WriteString("e")
		}
		printed.WriteString(strconv.Itoa(end - index))
		index = end
	}
	return printed.String()
}

// formatSets run-length encodes each row's set index.
func formatSets(sets []int) string {
	var runs []string
	for index := 0; index < len(sets); {
		end := index
		for end < len(sets) && sets[end] == sets[index] {
			end++
		}
		run := strconv.Itoa(sets[index])
		if end-index > 1 {
			run += "*" + strconv.Itoa(end-index)
		}
		runs = append(runs, run)
		index = end
	}
	return strings.Join(runs, ",")
}

// ParseSignatureRecord reads what Format printed.
func ParseSignatureRecord(text string) (SignatureRecord, error) {
	record := SignatureRecord{Roots: map[string]SignatureRecordRoot{}, ListedCount: -1}
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			continue
		}
		header, isHeader := strings.CutPrefix(line, "# ")
		if isHeader {
			if parseError := readSignatureRecordHeader(&record, header); parseError != nil {
				return SignatureRecord{}, parseError
			}
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			return SignatureRecord{}, fmt.Errorf("a root's line has %d fields: %q", len(fields), line)
		}
		unknown, placesError := parsePlaces(fields[2])
		if placesError != nil {
			return SignatureRecord{}, fmt.Errorf("%s: %w", fields[0], placesError)
		}
		sets, setsError := parseSets(fields[3], len(record.Sets))
		if setsError != nil {
			return SignatureRecord{}, fmt.Errorf("%s: %w", fields[0], setsError)
		}
		if len(sets) != len(unknown) {
			return SignatureRecord{}, fmt.Errorf("%s places %d rows and sets %d", fields[0], len(unknown), len(sets))
		}
		record.Roots[fields[0]] = SignatureRecordRoot{Digest: fields[1], Unknown: unknown, Sets: sets}
	}
	if record.EntryPoint == "" || record.ListedCount < 0 || len(record.Roots) == 0 {
		return SignatureRecord{}, fmt.Errorf("the record names no entry point, counts no classes or holds no roots")
	}
	return record, nil
}

// readSignatureRecordHeader reads one header line into the record; a line it does not know is the record's
// prose.
//
// Mutates: record the field the line names is filled in, which is how the parse builds the record
func readSignatureRecordHeader(record *SignatureRecord, header string) error {
	if rest, found := strings.CutPrefix(header, "tailwind "); found {
		version, entryPoint, hasEntry := strings.Cut(rest, " entry ")
		if !hasEntry {
			return fmt.Errorf("the first line names no entry point: %q", header)
		}
		record.TailwindVersion, record.EntryPoint = version, entryPoint
		return nil
	}
	if rest, found := strings.CutPrefix(header, "listed "); found {
		if _, scanError := fmt.Sscanf(rest, "%d targets %d skipped %d", &record.ListedCount, &record.TargetCount,
			&record.SkippedCount); scanError != nil {
			return fmt.Errorf("reading the counts %q: %w", header, scanError)
		}
		return nil
	}
	if rest, found := strings.CutPrefix(header, "dropped "); found {
		// Format joins the classes with one space each, and no class holds one.
		record.Dropped = append(record.Dropped, strings.Split(rest, " ")...)
		return nil
	}
	if rest, found := strings.CutPrefix(header, "set "); found {
		number, set, _ := strings.Cut(rest, " ")
		if index, parseError := strconv.Atoi(number); parseError != nil || index != len(record.Sets) {
			return fmt.Errorf("set %q is out of order", number)
		}
		record.Sets = append(record.Sets, set)
	}
	return nil
}

// parsePlaces reads formatPlaces' runs.
func parsePlaces(text string) ([]bool, error) {
	var unknown []bool
	for index := 0; index < len(text); {
		kind := text[index]
		if kind != 'e' && kind != 'u' {
			return nil, fmt.Errorf("places %q hold %q where a run's kind belongs", text, kind)
		}
		end := index + 1
		for end < len(text) && text[end] >= '0' && text[end] <= '9' {
			end++
		}
		count, parseError := strconv.Atoi(text[index+1 : end])
		if parseError != nil || count < 1 {
			return nil, fmt.Errorf("places %q hold a run with no count", text)
		}
		for range count {
			unknown = append(unknown, kind == 'u')
		}
		index = end
	}
	return unknown, nil
}

// parseSets reads formatSets' runs, each index within a table of tableSize sets.
func parseSets(text string, tableSize int) ([]int, error) {
	var sets []int
	for run := range strings.SplitSeq(text, ",") {
		number, repeat, isRun := strings.Cut(run, "*")
		index, indexError := strconv.Atoi(number)
		if indexError != nil || index < 0 || index >= tableSize {
			return nil, fmt.Errorf("sets %q name %q, outside the table of %d", text, number, tableSize)
		}
		count := 1
		if isRun {
			parsed, countError := strconv.Atoi(repeat)
			if countError != nil || parsed < 2 {
				return nil, fmt.Errorf("sets %q hold a run of %q", text, repeat)
			}
			count = parsed
		}
		for range count {
			sets = append(sets, index)
		}
	}
	return sets, nil
}
