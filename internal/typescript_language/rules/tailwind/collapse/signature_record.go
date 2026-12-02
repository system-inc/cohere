// The record TestSignatureAgreesWithTailwind holds the signature port to: Tailwind's own signatures, as
// the text Tailwind computes, written by tools/generate_signatures and read by the test (#1mcvp3r, #fje72wc).
//
// A signature is upstream's normal form of what a class compiles to, a short CSS block, so the record
// holds it as Tailwind printed it and a red prints Tailwind's beside this port's. Every assertion on a
// kept class is one of two. A class this port compiles exactly must print Tailwind's text, with collapse
// on and with collapse off. A class it cannot compile must have Tailwind's properties, read off Tailwind's
// collapsed text, inside its bound.
//
// # A ratchet on the port's classification
//
// Which classes are compared and which bounded is this port's own answer, exact or unknown, when the
// record was written: Tailwind cannot say which classes Go compiles. So the record names every class of
// the population this port left unknown, kept or not, and a class whose answer moves fails by name until
// the record is written again. A class that was exact and is now unknown is a regression to fix. A class
// that was unknown and is now exact is an improvement whose signature has never been compared, which is
// why it needs Tailwind to measure it.
//
// # What is generated rather than recorded
//
// No class is listed when it can be derived. The listed population is upstream's precomputed lookup:
// BuildClassList, each class also with every modifier it is offered that is not a number, less the classes
// upstream leaves out. Those are recorded by name, because upstream drops a `-x-0` whose signature equals
// `x-0`'s, and this port cannot compare two signatures it cannot compute, which on rotate, skew and space it
// cannot. The targets are the classes of canonical_singles_public that the listed population lacks.
//
// # The classes kept
//
// The record need not keep a signature for every class of the population. tools/generate_signatures
// chooses which, and says how; every kept class is compared, and the classification covers them all.
package tailwind

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text"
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
	// UnknownByRoot are the classes of the population whose collapsed signature this port could not
	// compile when the record was written, by the root they are recorded under, each root's sorted.
	UnknownByRoot map[string][]string
	// KeptRule says which classes the record keeps a signature for.
	KeptRule string
	// Signatures are Tailwind's answers for the classes the record keeps, by class.
	Signatures map[string]TailwindSignature
}

// signatureOpening and signatureClosing wrap every signature Tailwind prints, so the record leaves them
// out and keeps the lines between.
const (
	signatureOpening = ".x {\n"
	signatureClosing = "}\n"
)

// collapseOffMark follows a class's name on the line opening its signature with collapse off.
const collapseOffMark = "with collapse off"

// NewSignatureRecord writes the record for a measurement from Tailwind's answers, keeping the signatures of
// the classes kept holds, failing for a row Tailwind did not answer or a signature the record cannot hold.
func NewSignatureRecord(
	measurement SignatureMeasurement,
	tailwind map[string]TailwindSignature,
	tailwindVersion string,
	entryPoint string,
	dropped []string,
	kept map[string]bool,
) (SignatureRecord, error) {
	record := SignatureRecord{
		TailwindVersion: tailwindVersion,
		EntryPoint:      entryPoint,
		ListedCount:     measurement.ListedCount,
		TargetCount:     measurement.TargetCount,
		SkippedCount:    measurement.SkippedCount,
		Dropped:         slices.Sorted(slices.Values(dropped)),
		UnknownByRoot:   map[string][]string{},
		Signatures:      map[string]TailwindSignature{},
	}
	for root, rows := range measurement.Rows {
		for _, row := range rows {
			if row.IsUnknown() {
				record.UnknownByRoot[root] = append(record.UnknownByRoot[root], row.ClassName)
			}
			if !kept[row.ClassName] {
				continue
			}
			answer, answered := tailwind[row.ClassName]
			if !answered {
				return SignatureRecord{}, fmt.Errorf("no signature from Tailwind for %s", row.ClassName)
			}
			if strings.Contains(row.ClassName, " ") {
				return SignatureRecord{}, fmt.Errorf("the class %q holds a space, which the record cannot",
					row.ClassName)
			}
			for _, signature := range []string{answer.Collapsed, answer.Uncollapsed} {
				if _, holdable := signatureLines(signature); !holdable {
					return SignatureRecord{}, fmt.Errorf("the signature of %s is not one the record can hold: %q",
						row.ClassName, signature)
				}
			}
			record.Signatures[row.ClassName] = answer
		}
	}
	for _, classes := range record.UnknownByRoot {
		slices.Sort(classes)
	}
	return record, nil
}

// Unknown is every class the record holds unknown, sorted.
func (record SignatureRecord) Unknown() []string {
	var classes []string
	for _, rootClasses := range record.UnknownByRoot {
		classes = append(classes, rootClasses...)
	}
	slices.Sort(classes)
	return classes
}

// signatureLines is the lines of a signature between its opening and closing, each still indented as
// Tailwind indented it, and whether the record can hold it: wrapped as every signature is, with every line
// between indented, so no line of it reads as a class.
func signatureLines(signature string) ([]string, bool) {
	if signature == "" {
		return nil, true
	}
	inner, opened := strings.CutPrefix(signature, signatureOpening)
	inner, closed := strings.CutSuffix(inner, signatureClosing)
	if !opened || !closed {
		return nil, false
	}
	if inner == "" {
		return nil, true
	}
	lines := strings.Split(strings.TrimSuffix(inner, "\n"), "\n")
	for _, line := range lines {
		if !strings.HasPrefix(line, "  ") || text.TrimWhitespace(line) == "" {
			return nil, false
		}
	}
	return lines, true
}

// signatureRecordHeader is the record's explanation of itself, printed under its first line so the file
// says what it is to someone who opens it rather than the test.
const signatureRecordHeader = "# Tailwind's signatures for the classes the signature port is held to (#1mcvp3r,\n" +
	"# #fje72wc). A class's indented lines are its signature with collapse on, between `.x {` and `}`,\n" +
	"# and the same under `<class> " + collapseOffMark + "` when that signature differs. `-` after a class\n" +
	"# is one that compiles to nothing. `# unknown` names every class the Go port could not compile when\n" +
	"# this was written, kept or not, a ratchet: a class whose classification moves fails until\n" +
	"# tools/generate_signatures writes this again. `# unknown <prefix>* a b` names <prefix>a and\n" +
	"# <prefix>b, a root's classes written once as the root and their values.\n"

// classListLineWidth is about how wide a line of dropped or unknown classes is printed.
const classListLineWidth = 100

// unknownPrefixMark ends the first word of an unknown line that names a prefix rather than a class.
const unknownPrefixMark = "*"

// Format prints the record: a header, the counts, the dropped and the unknown classes, then each kept
// class in name order with its signature. A root's unknown classes print as the root's prefix and their
// values, and those equal to their root among the classes printed whole.
func (record SignatureRecord) Format() string {
	var printed strings.Builder
	printed.WriteString("# tailwind " + record.TailwindVersion + " entry " + record.EntryPoint + "\n")
	printed.WriteString(signatureRecordHeader)
	fmt.Fprintf(&printed, "# listed %d targets %d skipped %d\n", record.ListedCount, record.TargetCount,
		record.SkippedCount)
	printed.WriteString("# kept " + record.KeptRule + "\n")
	writeClassList(&printed, "dropped", record.Dropped)
	var bare []string
	for _, root := range slices.Sorted(maps.Keys(record.UnknownByRoot)) {
		var values []string
		for _, className := range record.UnknownByRoot[root] {
			if value, extends := strings.CutPrefix(className, root+"-"); extends {
				values = append(values, value)
			} else {
				bare = append(bare, className)
			}
		}
		writeClassList(&printed, "unknown "+root+"-"+unknownPrefixMark, values)
	}
	slices.Sort(bare)
	writeClassList(&printed, "unknown", bare)
	for _, className := range slices.Sorted(maps.Keys(record.Signatures)) {
		answer := record.Signatures[className]
		writeRecordedSignature(&printed, className, answer.Collapsed)
		if answer.Uncollapsed != answer.Collapsed {
			writeRecordedSignature(&printed, className+" "+collapseOffMark, answer.Uncollapsed)
		}
	}
	return printed.String()
}

// writeClassList prints classes as `# <name>` lines of about classListLineWidth, one space between classes.
//
// Mutates: printed gains the lines, which is the printing Format asks for
func writeClassList(printed *strings.Builder, name string, classes []string) {
	line := ""
	for _, className := range classes {
		if line != "" && len("# "+name+" "+line)+1+len(className) > classListLineWidth {
			printed.WriteString("# " + name + " " + line + "\n")
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += className
	}
	if line != "" {
		printed.WriteString("# " + name + " " + line + "\n")
	}
}

// writeRecordedSignature prints one signature under its heading, the heading followed by `-` for a class
// that compiles to nothing. NewSignatureRecord has refused every signature signatureLines cannot hold.
//
// Mutates: printed gains the lines, which is the printing Format asks for
func writeRecordedSignature(printed *strings.Builder, heading string, signature string) {
	if signature == "" {
		printed.WriteString(heading + " -\n")
		return
	}
	printed.WriteString(heading + "\n")
	lines, _ := signatureLines(signature)
	for _, line := range lines {
		printed.WriteString(line + "\n")
	}
}

// ParseSignatureRecord reads what Format printed.
func ParseSignatureRecord(recordText string) (SignatureRecord, error) {
	record := SignatureRecord{
		UnknownByRoot: map[string][]string{},
		Signatures:    map[string]TailwindSignature{},
		ListedCount:   -1,
	}
	// heading is the class and side the indented lines being read belong to.
	var heading struct {
		className   string
		uncollapsed bool
		nothing     bool
		lines       []string
	}
	finish := func() {
		if heading.className == "" {
			return
		}
		signature := ""
		if !heading.nothing {
			signature = signatureOpening
			for _, line := range heading.lines {
				signature += line + "\n"
			}
			signature += signatureClosing
		}
		answer := record.Signatures[heading.className]
		answer.Uncollapsed = signature
		if !heading.uncollapsed {
			answer.Collapsed = signature
		}
		record.Signatures[heading.className] = answer
		heading.className, heading.lines = "", nil
	}
	for line := range strings.SplitSeq(recordText, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "  ") {
			if heading.className == "" || heading.nothing {
				return SignatureRecord{}, fmt.Errorf("a signature's line belongs to no class: %q", line)
			}
			heading.lines = append(heading.lines, line)
			continue
		}
		finish()
		header, isHeader := strings.CutPrefix(line, "# ")
		if isHeader {
			if parseError := readSignatureRecordHeader(&record, header); parseError != nil {
				return SignatureRecord{}, parseError
			}
			continue
		}
		className, rest, _ := strings.Cut(line, " ")
		rest, heading.nothing = strings.CutSuffix(rest, "-")
		rest = text.TrimWhitespace(rest)
		_, seen := record.Signatures[className]
		switch {
		case rest == "" && !seen:
		case rest == collapseOffMark && seen:
		default:
			return SignatureRecord{}, fmt.Errorf("a class's line is out of place or malformed: %q", line)
		}
		heading.className = className
		heading.uncollapsed = rest == collapseOffMark
	}
	finish()
	if record.EntryPoint == "" || record.ListedCount < 0 {
		return SignatureRecord{}, fmt.Errorf("the record names no entry point or counts no classes")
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
	if rest, found := strings.CutPrefix(header, "kept "); found {
		record.KeptRule = rest
		return nil
	}
	// writeClassList joins the classes with one space each, and no class holds one.
	if rest, found := strings.CutPrefix(header, "dropped "); found {
		record.Dropped = append(record.Dropped, strings.Split(rest, " ")...)
		return nil
	}
	if rest, found := strings.CutPrefix(header, "unknown "); found {
		classes := strings.Split(rest, " ")
		prefix, isPrefix := strings.CutSuffix(classes[0], unknownPrefixMark)
		if !isPrefix {
			for _, className := range classes {
				record.UnknownByRoot[className] = append(record.UnknownByRoot[className], className)
			}
			return nil
		}
		root := strings.TrimSuffix(prefix, "-")
		for _, value := range classes[1:] {
			record.UnknownByRoot[root] = append(record.UnknownByRoot[root], prefix+value)
		}
	}
	return nil
}
