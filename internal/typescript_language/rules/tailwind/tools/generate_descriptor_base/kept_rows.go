package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"

	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// measuringTheme is the design system the rows are measured against, relative to the module's root: the
// generators' own independent theme, which shares no `@theme` with any consumer, loaded through the vendored
// tailwindcss so the measurement reads the same on every machine.
const measuringTheme = "internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/testdata/independent_theme.css"

// typedValues is the arbitrary value a shape writes for a ByType cell, with its data type as the hint, so
// Lookup reads exactly that cell, as Tailwind trusts an annotation rather than inferring.
var typedValues = map[tailwind.DataType]string{
	tailwind.DataTypeColor:          "#0088cc",
	tailwind.DataTypeLength:         "3px",
	tailwind.DataTypePercentage:     "50%",
	tailwind.DataTypeRatio:          "16/9",
	tailwind.DataTypeNumber:         "1.5",
	tailwind.DataTypeInteger:        "3",
	tailwind.DataTypeUrl:            "url(a.png)",
	tailwind.DataTypePosition:       "center",
	tailwind.DataTypeBackgroundSize: "cover",
	tailwind.DataTypeLineWidth:      "thin",
	tailwind.DataTypeImage:          "url(a.png)",
	tailwind.DataTypeFamilyName:     "Inter",
	tailwind.DataTypeGenericName:    "serif",
	tailwind.DataTypeAbsoluteSize:   "small",
	tailwind.DataTypeRelativeSize:   "larger",
	tailwind.DataTypeAngle:          "45deg",
	tailwind.DataTypeVector:         "1_2_3",
}

// The shapes of the cells no data type or theme key names: a bare value that reaches the `@none` step, which is
// a bare number or a fraction, a colour keyword, and an arbitrary value nothing infers, which reads the axis's
// fallback.
const (
	noneValue         = "4"
	colorKeywordValue = "current"
	fallbackValue     = "(--x)"
)

// axisModifiers is the modifier a shape writes for each axis: none, an opacity, and `none`, the one named
// modifier ModifierAxisFor reads as themed.
var axisModifiers = map[string]string{"Absent": "", "Alpha": "/50", "Themed": "/none"}

// rowMeasurement is one routed root's measurement: each shape Tailwind compiled for its row, with the row's
// answer and the answer once the row is taken out, which is the registration's, and the first shape whose two
// answers differ, empty when the registration answers every one as the row does.
type rowMeasurement struct {
	shapes       []measuredShape
	keepingShape string
}

// measuredShape is one compiled shape of a row and its two answers, as Lookup gives them.
type measuredShape struct {
	className    string
	withRow      string
	registration string
}

// keptRows is which of sharedRoots keep their row in baseDescriptors, measured rather than listed. A root no
// registration table routes keeps its row, since its row is all that answers it. A negative root a registration
// routes, `-m` under `m` with SupportsNegative, keeps none, as be8a13a99 measured. A positive root a registration
// routes keeps its row unless the registration answers every shape its row answers: each shape is one cell of the
// row written as a class (shapesOf), and it counts only when Tailwind compiles it, since a row answers whatever
// reaches it and a class Tailwind refuses says nothing about the row. A counted shape is parsed and looked up twice
// on the live design system, with the row and without it, and one whose answer the row alone gives keeps the row.
// measurements is every measured root's account.
func keptRows(sharedRoots []string, entries map[string]*rootEntry, frameworkNamespaces map[string]bool,
	resolveRoot string, tailwindVersion string) (kept map[string]bool, measurements map[string]rowMeasurement,
	measureError error) {
	entryPoint, entryError := filepath.Abs(measuringTheme)
	if entryError != nil {
		return nil, nil, entryError
	}
	packageRoot, packageError := vendored.TailwindPackageRoot()
	if packageError != nil {
		return nil, nil, packageError
	}
	system, loadError := tailwind.LoadDesignSystem(tailwind.LoadOptions{
		EntryPoint:          entryPoint,
		TailwindPackageRoot: packageRoot,
	})
	if loadError != nil {
		return nil, nil, fmt.Errorf("loading %s to measure the rows against: %w", measuringTheme, loadError)
	}
	table := tailwind.NewTable(system)
	// Every row is the one this run prints, never the committed one NewTable started from.
	for _, root := range sharedRoots {
		table.Descriptors[root] = descriptorOf(entries[root], frameworkNamespaces)
	}

	kept = map[string]bool{}
	shapesByRoot := map[string][]string{}
	var everyShape []string
	for _, root := range sharedRoots {
		routed, negative := routing(root)
		switch {
		case !routed:
			kept[root] = true
		case negative:
		default:
			shapesByRoot[root] = shapesOf(root, table.Descriptors[root], table)
			everyShape = append(everyShape, shapesByRoot[root]...)
		}
	}
	compiled, compileError := compiledShapes(everyShape, entryPoint, resolveRoot, tailwindVersion)
	if compileError != nil {
		return nil, nil, compileError
	}

	measurements = map[string]rowMeasurement{}
	for _, root := range sortedKeys(shapesByRoot) {
		var counted []string
		for _, shape := range shapesByRoot[root] {
			if compiled[shape] {
				counted = append(counted, shape)
			}
		}
		measurement := measureRow(table, system, root, counted)
		measurements[root] = measurement
		if measurement.keepingShape != "" {
			kept[root] = true
		}
	}
	return kept, measurements, nil
}

// compiledShapes is which of shapes Tailwind compiles against the design system at entryPoint, asked of the
// tailwindcss installed under resolveRoot in one call to compiles.mjs beside this file. The vendored snapshot
// holds Tailwind's stylesheets and none of its engine, so the install is the engine, and it is refused unless it
// is the version the inputs and the snapshot are.
func compiledShapes(shapes []string, entryPoint string, resolveRoot string,
	tailwindVersion string) (map[string]bool, error) {
	directory, directoryError := toolDirectory()
	if directoryError != nil {
		return nil, directoryError
	}
	unique := slices.Compact(slices.Sorted(slices.Values(shapes)))
	input, encodeError := json.Marshal(unique)
	if encodeError != nil {
		return nil, encodeError
	}
	command := exec.Command("node", filepath.Join(directory, "compiles.mjs"), entryPoint, "--resolve-root", resolveRoot)
	command.Stdin = bytes.NewReader(input)
	command.Stderr = os.Stderr
	output, runError := command.Output()
	if runError != nil {
		return nil, fmt.Errorf("asking Tailwind which shapes compile: %w", runError)
	}
	var answer struct {
		TailwindVersion string `json:"tailwindVersion"`
		Compiles        []bool `json:"compiles"`
	}
	if decodeError := json.Unmarshal(output, &answer); decodeError != nil {
		return nil, fmt.Errorf("reading compiles.mjs's answer: %w", decodeError)
	}
	if answer.TailwindVersion != tailwindVersion || answer.TailwindVersion != vendored.TailwindVersion {
		return nil, fmt.Errorf("the tailwindcss under %s is %s, and the inputs are %s and the vendored snapshot %s",
			resolveRoot, answer.TailwindVersion, tailwindVersion, vendored.TailwindVersion)
	}
	if len(answer.Compiles) != len(unique) {
		return nil, fmt.Errorf("compiles.mjs answered %d of %d shapes", len(answer.Compiles), len(unique))
	}
	compiled := make(map[string]bool, len(unique))
	for index, shape := range unique {
		compiled[shape] = answer.Compiles[index]
	}
	return compiled, nil
}

// routing is whether a registration table answers root before its row is read, as Table.Lookup routes a
// candidate: by its undashed name, and a dashed one only when the registration supports negation.
func routing(root string) (routed bool, negative bool) {
	name := root
	if trimmed, isNegative := cutDash(root); isNegative {
		name, negative = trimmed, true
	}
	if utility, known := tailwind.FrameworkFunctionalUtilities[name]; known {
		return !negative || utility.SupportsNegative, negative
	}
	if utility, known := tailwind.FrameworkMultiDeclarationUtilities[name]; known {
		return !negative || utility.SupportsNegative, negative
	}
	return false, negative
}

// cutDash is root without its leading dash, and whether it had one.
func cutDash(root string) (string, bool) {
	if len(root) > 1 && root[0] == '-' {
		return root[1:], true
	}
	return root, false
}

// measureRow looks up each of root's shapes, every candidate a shape parses to whose root is root, with its row
// in table and without it, and puts the row back before it returns.
func measureRow(table *tailwind.Table, system *tailwind.LoadedDesignSystem, root string,
	shapes []string) rowMeasurement {
	row := table.Descriptors[root]
	defer func() { table.Descriptors[root] = row }()
	var measurement rowMeasurement
	for _, shape := range shapes {
		candidates := tailwind.ParseCandidate(shape, system)
		for index := range candidates {
			candidate := &candidates[index]
			if candidate.Kind != tailwind.ParsedCandidateKindFunctional || candidate.Root != root {
				continue
			}
			table.Descriptors[root] = row
			withRow, answeredWithRow := table.Lookup(candidate)
			delete(table.Descriptors, root)
			withoutRow, answeredWithoutRow := table.Lookup(candidate)
			measurement.shapes = append(measurement.shapes, measuredShape{
				className:    shape,
				withRow:      answerText(withRow, answeredWithRow),
				registration: answerText(withoutRow, answeredWithoutRow),
			})
			differs := !answeredWithoutRow || withRow.Count != withoutRow.Count ||
				!slices.Equal(withRow.Order, withoutRow.Order)
			if answeredWithRow && differs && measurement.keepingShape == "" {
				measurement.keepingShape = shape
			}
		}
	}
	return measurement
}

// answerText is one Lookup answer as the summary prints it: `[order]#count`, or `declined`.
func answerText(answer tailwind.Reading, answered bool) string {
	if !answered {
		return "declined"
	}
	return fmt.Sprintf("%v#%d", answer.Order, answer.Count)
}

// shapesOf is a class for each cell of root's row: on each axis the row has, its empty form, a typed value for
// each ByType cell, a theme key for each ByNamespace cell the measuring theme holds a key in, and the fallback's
// value, and on the absent axis a class for each ByLiteral cell.
func shapesOf(root string, row *tailwind.Descriptor, table *tailwind.Table) []string {
	var shapes []string
	for _, literal := range sortedKeys(row.ByLiteral) {
		shapes = append(shapes, root+"-"+literal)
	}
	for _, axis := range []struct {
		name     string
		readings tailwind.AxisReadings
	}{{"Absent", row.Absent}, {"Alpha", row.Alpha}, {"Themed", row.Themed}} {
		modifier := axisModifiers[axis.name]
		if axis.readings.Empty != nil {
			shapes = append(shapes, root+modifier)
		}
		dataTypes := make([]string, 0, len(axis.readings.ByType))
		for dataType := range axis.readings.ByType {
			dataTypes = append(dataTypes, string(dataType))
		}
		sort.Strings(dataTypes)
		for _, dataType := range dataTypes {
			if value, known := typedValues[tailwind.DataType(dataType)]; known {
				shapes = append(shapes, root+"-["+dataType+":"+value+"]"+modifier)
			}
		}
		for _, namespace := range sortedKeys(axis.readings.ByNamespace) {
			switch namespace {
			case "@none":
				shapes = append(shapes, root+"-"+noneValue+modifier)
			case "@colorKeyword":
				shapes = append(shapes, root+"-"+colorKeywordValue+modifier)
			default:
				if keys := sortedKeys(table.KeysByNamespace[namespace]); len(keys) > 0 {
					shapes = append(shapes, root+"-"+keys[0]+modifier)
				}
			}
		}
		if axis.readings.Fallback.Count > 0 || len(axis.readings.Fallback.Order) > 0 {
			shapes = append(shapes, root+"-"+fallbackValue+modifier)
		}
	}
	return shapes
}

// sortedKeys is a map's keys, sorted, so the shapes are written in one order every run.
func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// descriptorOf is entry as the row writeDescriptor prints for it, built as the Descriptor NewTable would read
// from the printed file: the same cells, the same fallback elision in ByType, and only the framework's namespaces
// and the two pseudo-namespaces in ByNamespace.
func descriptorOf(entry *rootEntry, frameworkNamespaces map[string]bool) *tailwind.Descriptor {
	descriptor := &tailwind.Descriptor{Root: entry.Root, ByLiteral: readingMap(entry.ReadingByLiteral, nil, nil)}
	for _, typeName := range entry.TypeList {
		descriptor.TypeList = append(descriptor.TypeList, tailwind.DataType(typeName))
	}
	for _, axis := range axes {
		fallback := axis.fallback(entry)
		readings := tailwind.AxisReadings{ByNamespace: readingMap(axis.byNamespace(entry), nil, frameworkNamespaces)}
		for key, value := range readingMap(axis.byType(entry), fallback, nil) {
			if readings.ByType == nil {
				readings.ByType = map[tailwind.DataType]tailwind.Reading{}
			}
			readings.ByType[tailwind.DataType(key)] = value
		}
		if fallback != nil {
			readings.Fallback = readingOf(fallback)
		}
		if empty := axis.empty(entry); empty != nil {
			emptyReading := readingOf(empty)
			readings.Empty = &emptyReading
		}
		switch axis.goName {
		case "Absent":
			descriptor.Absent = readings
		case "Alpha":
			descriptor.Alpha = readings
		default:
			descriptor.Themed = readings
		}
	}
	return descriptor
}

// readingMap is entries as writeStringReadingMap keeps them: no nil reading, none equal to fallback when there
// is one, and, when keep is non-nil, only the pseudo-namespaces and the keys keep holds. Nil when nothing is kept,
// as the printed row then has no map at all.
func readingMap(entries map[string]*reading, fallback *reading, keep map[string]bool) map[string]tailwind.Reading {
	var kept map[string]tailwind.Reading
	for key, value := range entries {
		if value == nil {
			continue
		}
		if keep != nil && key != namespaceColorKeyword && key != namespaceNone && !keep[key] {
			continue
		}
		if fallback != nil && readingKey(value) == readingKey(fallback) {
			continue
		}
		if kept == nil {
			kept = map[string]tailwind.Reading{}
		}
		kept[key] = readingOf(value)
	}
	return kept
}

// readingOf is the extractor's reading as the port's Reading.
func readingOf(value *reading) tailwind.Reading {
	return tailwind.Reading{Order: value.Order, Count: value.Count}
}
