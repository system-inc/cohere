// Command generate_suggestions turns Tailwind's suggestion recipes into Go.
//
// Usage:
//
//	node internal/typescript_language/rules/tailwind/tools/generate_suggestions/enumerate.mjs \
//	    --resolve-root <dir> > suggestions.json
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_suggestions -input suggestions.json \
//	    -output internal/typescript_language/rules/tailwind/collapse/framework_suggestions_table.go [-check]
//
// The table is what BuildClassList resolves against a run's theme to rebuild `getClassList()`, the
// population upstream's arbitraryUtilities pass searches (#15swfzq unit 1b). It holds recipes only:
// literal values, namespaces, and the flags for fractions, defaults and the spacing scale. No theme key
// crosses into it, because enumerate.mjs probes a theme of its own making, one key per namespace, and
// records which namespace each key came from rather than the key.
//
// One input rather than several, unlike generate_statics. That tool intersects real design systems
// because a real theme's `@utility` blocks register beside the framework's; the probe theme declares
// none, so what it registers is the framework's alone. Whether the recipes hold on real themes is the
// class-list differential's question, asked on three of them.
//
// The table is written as several files beside -output, so each stays within the house's limit on lines:
// -output holds the scales and the statics and joins FrameworkSuggestions, framework_root_properties_table.go
// holds FrameworkRootProperties, and framework_suggestions_part_<n>_table.go hold FrameworkSuggestions' roots,
// packed in order. A literal too wide for its line is broken by the generator, its fields a field to a line and
// its values filled across lines, and a part an earlier run wrote and this one does not is removed.
//
// -check renders from the input and fails if any of those files on disk differs, or a part is left over, so a
// Tailwind upgrade that changes a recipe is a diff a reviewer reads rather than a class that quietly stops being
// listed.
//
// Node is required to produce the input and never to use the result.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
)

// rootPropertiesName is the file FrameworkRootProperties is written to, beside the table.
const rootPropertiesName = "framework_root_properties_table.go"

// partPattern is every FrameworkSuggestions part's file name, as filepath.Glob reads it, so a part an earlier run
// wrote is found.
const partPattern = "framework_suggestions_part_*_table.go"

// fileLineLimit is the most lines a file of the table may hold: the house's limit for a file, cohere-go's
// consistency-no-long-file, which judges the table as it judges any file.
const fileLineLimit = 2000

// partOverheadLines is a part's lines besides its roots: its header and package clause, its doc comment, and its
// map's opening and closing lines.
const partOverheadLines = 10

// generatedFile is one file of the table: its name beside -output, and its Go source.
type generatedFile struct {
	name    string
	content []byte
}

type suggestionList struct {
	Literals            []string `json:"literals"`
	SpacingScale        bool     `json:"spacingScale"`
	Namespaces          []string `json:"namespaces"`
	Fractions           bool     `json:"fractions"`
	HasDefault          bool     `json:"hasDefault"`
	DefaultWhenThemeKey string   `json:"defaultWhenThemeKey"`
}

type suggestionGroup struct {
	SupportsNegative bool           `json:"supportsNegative"`
	Values           suggestionList `json:"values"`
	Modifiers        suggestionList `json:"modifiers"`
}

type rootProperties struct {
	Colour    []string `json:"colour"`
	Other     []string `json:"other"`
	Arbitrary []string `json:"arbitrary"`
}

type suggestionsFile struct {
	TailwindVersion           string                       `json:"tailwindVersion"`
	ProbedNamespaces          int                          `json:"probedNamespaces"`
	DefaultSpacingSuggestions []string                     `json:"defaultSpacingSuggestions"`
	SuggestedFractions        []string                     `json:"suggestedFractions"`
	Statics                   map[string]bool              `json:"statics"`
	NestedStatics             []string                     `json:"nestedStatics"`
	RootProperties            map[string]rootProperties    `json:"rootProperties"`
	Functional                map[string][]suggestionGroup `json:"functional"`
}

func main() {
	input := flag.String("input", "", "path to the JSON enumerate.mjs wrote")
	output := flag.String("output", "", "path to write the generated Go file")
	check := flag.Bool("check", false, "fail if the file at -output differs from what the input renders")
	flag.Parse()

	if *input == "" || *output == "" {
		fail("-input and -output are both required")
	}
	raw, readError := os.ReadFile(*input)
	if readError != nil {
		fail("read %s: %v", *input, readError)
	}
	var file suggestionsFile
	if decodeError := json.Unmarshal(raw, &file); decodeError != nil {
		fail("parse %s: %v", *input, decodeError)
	}
	if len(file.Functional) == 0 ||
		len(file.Statics) == 0 ||
		len(file.DefaultSpacingSuggestions) == 0 ||
		len(file.SuggestedFractions) == 0 {
		fail(
			"%s is missing recipes, statics, the spacing scale or the fractions, so it is not a whole extraction",
			*input,
		)
	}

	files, renderError := render(file, filepath.Base(*output))
	if renderError != nil {
		fail("render: %v", renderError)
	}
	directory := filepath.Dir(*output)
	written := map[string]bool{}
	for _, generated := range files {
		written[generated.name] = true
	}
	// A part an earlier run wrote and this one does not is stale too, since the package would hold its roots twice.
	committedParts, partsError := filepath.Glob(filepath.Join(directory, partPattern))
	if partsError != nil {
		fail("list %s: %v", partPattern, partsError)
	}

	if *check {
		for _, generated := range files {
			path := filepath.Join(directory, generated.name)
			existing, readError := os.ReadFile(path)
			if readError != nil {
				fail("read %s: %v", path, readError)
			}
			if !bytes.Equal(existing, generated.content) {
				fail("%s is stale: Tailwind's recipes changed, so regenerate it and read the diff", path)
			}
		}
		for _, part := range committedParts {
			if !written[filepath.Base(part)] {
				fail("%s is a part this input no longer renders, so regenerate and read the diff", part)
			}
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_suggestions: %s and its %d files beside it are current\n", *output,
			len(files)-1)
		return
	}
	for _, generated := range files {
		path := filepath.Join(directory, generated.name)
		if writeError := os.WriteFile(path, generated.content, 0o644); writeError != nil {
			fail("write %s: %v", path, writeError)
		}
	}
	for _, part := range committedParts {
		if written[filepath.Base(part)] {
			continue
		}
		if removeError := os.Remove(part); removeError != nil {
			fail("remove the stale %s: %v", part, removeError)
		}
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"generate_suggestions: %d functional roots, %d statics\n",
		len(file.Functional),
		len(file.Statics),
	)
}

// render is the table's files, the one named tableName first: the recipes' scales and the statics in it,
// FrameworkRootProperties in rootPropertiesName, and FrameworkSuggestions in parts, each a file the house's limit
// on lines can hold, which tableName joins.
func render(file suggestionsFile, tableName string) ([]generatedFile, error) {
	var body bytes.Buffer
	fmt.Fprintf(
		&body,
		`// Code generated by internal/typescript_language/rules/tailwind/tools/generate_suggestions. DO NOT EDIT.
//
// Generated against Tailwind %s, probing %d theme namespaces.
//
// Every functional root's suggestion recipe, as its `+"`suggest`"+` call registers it, and every static
// with whether the class list holds it. BuildClassList resolves these against a run's theme to rebuild
// `+"`getClassList()`"+`. The recipes hold namespaces, never keys: the keys are the repository's.
//
// Regenerate with:
//
//	node internal/typescript_language/rules/tailwind/tools/generate_suggestions/enumerate.mjs \
//	    --resolve-root <dir> > suggestions.json
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_suggestions -input suggestions.json \
//	    -output internal/typescript_language/rules/tailwind/collapse/framework_suggestions_table.go

package tailwind

import "maps"

// DefaultSpacingSuggestions is upstream's DEFAULT_SPACING_SUGGESTIONS, the scale a spacing root offers
// when the theme sets `+"`--spacing`"+`.
var DefaultSpacingSuggestions = %s

// SuggestedFractions is the list upstream's `+"`suggest`"+` appends for a root that supports fractions.
var SuggestedFractions = %s

// FrameworkStaticSuggested is every static the framework registers, true when the class list holds
// it. The false ones are the deprecated spellings Tailwind still compiles and no longer offers, whose
// `+"`suggest`"+` returns nothing.
var FrameworkStaticSuggested = map[string]bool{
`,
		file.TailwindVersion,
		file.ProbedNamespaces,
		stringSlice(file.DefaultSpacingSuggestions).render(0, len("var DefaultSpacingSuggestions = ")),
		stringSlice(file.SuggestedFractions).render(0, len("var SuggestedFractions = ")),
	)

	names := make([]string, 0, len(file.Statics))
	for name := range file.Statics {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(&body, "\t%s: %t,\n", strconv.Quote(name), file.Statics[name])
	}
	body.WriteString(`}

// FrameworkStaticNested are the statics whose compiled body holds a rule or an at-rule beside its
// declarations, which FrameworkStaticDeclarations flattens away, so a signature reads them as unknown.
var FrameworkStaticNested = map[string]bool{
`)
	nested := append([]string(nil), file.NestedStatics...)
	sort.Strings(nested)
	for _, name := range nested {
		fmt.Fprintf(&body, "\t%s: true,\n", strconv.Quote(name))
	}
	body.WriteString("}\n")

	var rootPropertiesSource bytes.Buffer
	rootPropertiesSource.WriteString(sideHeader("FrameworkRootProperties", tableName))
	rootPropertiesSource.WriteString(
		`// FrameworkRootProperties is every property a functional root's classes were seen to declare in a
// signature, under either feature set, across every suggested value, modifier and arbitrary shape the
// generator probed, split by the arm upstream picks: a named colour, any other named value or the bare
// root, and an arbitrary value. The bound a class this port cannot compile is held to.
var FrameworkRootProperties = map[string]RootProperties{
`)
	propertyRoots := make([]string, 0, len(file.RootProperties))
	for root := range file.RootProperties {
		propertyRoots = append(propertyRoots, root)
	}
	sort.Strings(propertyRoots)
	// gofmt aligns a map's values on the widest key among their neighbours, so an entry is measured at the
	// widest key in the map: a tab, the key and its colon, and a space.
	keyWidth := 0
	for _, root := range propertyRoots {
		keyWidth = max(keyWidth, utf8.RuneCountInString(strconv.Quote(root)))
	}
	for _, root := range propertyRoots {
		properties := file.RootProperties[root]
		entry := goLiteral{fields: []goField{
			{key: "Colour", literal: stringSlice(properties.Colour)},
			{key: "Other", literal: stringSlice(properties.Other)},
			{key: "Arbitrary", literal: stringSlice(properties.Arbitrary)},
		}}
		fmt.Fprintf(&rootPropertiesSource, "\t%s: %s,\n", strconv.Quote(root),
			entry.render(1, consistency_no_long_line.TabColumns+keyWidth+len(": ")))
	}
	rootPropertiesSource.WriteString("}\n")

	roots := make([]string, 0, len(file.Functional))
	for root := range file.Functional {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	entries := make([]string, 0, len(roots))
	for _, root := range roots {
		var entry strings.Builder
		fmt.Fprintf(&entry, "\t%s: {\n", strconv.Quote(root))
		for _, group := range file.Functional[root] {
			var fields []goField
			if group.SupportsNegative {
				fields = append(fields, goField{key: "SupportsNegative", text: "true"})
			}
			fields = append(fields,
				goField{key: "Values", literal: list(group.Values)},
				goField{key: "Modifiers", literal: list(group.Modifiers)},
			)
			fmt.Fprintf(&entry, "\t\t%s,\n", goLiteral{fields: fields}.render(2, 2*consistency_no_long_line.TabColumns))
		}
		entry.WriteString("\t},\n")
		entries = append(entries, entry.String())
	}
	parts := packedParts(entries)

	fmt.Fprintf(&body, `
// FrameworkSuggestions is every functional root's suggestion groups, in registration order. The roots are
// written in %d parts, each a file the house's limit on lines can hold, and joined here.
var FrameworkSuggestions = joinedSuggestions(
`, len(parts))
	for index := range parts {
		fmt.Fprintf(&body, "\t%s,\n", partVariable(index+1))
	}
	body.WriteString(`)

// joinedSuggestions is every part's roots in one map. No root is in two parts.
func joinedSuggestions(parts ...map[string][]SuggestionGroup) map[string][]SuggestionGroup {
	joined := map[string][]SuggestionGroup{}
	for _, part := range parts {
		maps.Copy(joined, part)
	}
	return joined
}
`)

	files := []generatedFile{}
	for _, unformatted := range []struct {
		name   string
		source []byte
	}{{tableName, body.Bytes()}, {rootPropertiesName, rootPropertiesSource.Bytes()}} {
		formatted, formatError := format.Source(unformatted.source)
		if formatError != nil {
			return nil, fmt.Errorf("%s: %w", unformatted.name, formatError)
		}
		files = append(files, generatedFile{name: unformatted.name, content: formatted})
	}
	for index, part := range parts {
		var source bytes.Buffer
		source.WriteString(sideHeader(fmt.Sprintf("Part %d of FrameworkSuggestions", index+1), tableName))
		fmt.Fprintf(&source, "// %s is part %d of FrameworkSuggestions, which %s joins.\n",
			partVariable(index+1), index+1, tableName)
		fmt.Fprintf(&source, "var %s = map[string][]SuggestionGroup{\n", partVariable(index+1))
		for _, entry := range part {
			source.WriteString(entry)
		}
		source.WriteString("}\n")
		formatted, formatError := format.Source(source.Bytes())
		if formatError != nil {
			return nil, fmt.Errorf("%s: %w", partName(index+1), formatError)
		}
		files = append(files, generatedFile{name: partName(index + 1), content: formatted})
	}
	for _, generated := range files {
		if lines := bytes.Count(generated.content, []byte("\n")); lines > fileLineLimit {
			return nil, fmt.Errorf("%s would hold %d lines, past the %d a file may hold", generated.name, lines,
				fileLineLimit)
		}
	}
	return files, nil
}

// packedParts is entries, each one root's lines, packed in order into parts that each stay within fileLineLimit
// with the part's own header and its map's opening and closing lines.
func packedParts(entries []string) [][]string {
	var parts [][]string
	lines := 0
	for _, entry := range entries {
		entryLines := strings.Count(entry, "\n")
		if len(parts) == 0 || lines+entryLines > fileLineLimit {
			parts = append(parts, nil)
			lines = partOverheadLines
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], entry)
		lines += entryLines
	}
	return parts
}

// sideHeader opens a file beside the table: the line go/ast.IsGenerated reads, what the file holds, and the
// package clause.
func sideHeader(holds string, tableName string) string {
	return "// Code generated by internal/typescript_language/rules/tailwind/tools/generate_suggestions. " +
		"DO NOT EDIT.\n//\n" +
		"// " + holds + ", which " + tableName + "'s header describes, in a file of its own so each\n" +
		"// file stays within the house's limit on lines.\n\npackage tailwind\n\n"
}

// partName is the file the part numbered number is written to, which partPattern matches.
func partName(number int) string {
	return fmt.Sprintf("framework_suggestions_part_%d_table.go", number)
}

// partVariable is the map the part numbered number declares, which the table joins.
func partVariable(number int) string {
	return fmt.Sprintf("frameworkSuggestionsPart%d", number)
}

// list is one SuggestionList literal, leaving out the zero fields.
func list(recipe suggestionList) goLiteral {
	literal := goLiteral{typeName: "SuggestionList"}
	if len(recipe.Literals) > 0 {
		literal.fields = append(literal.fields, goField{key: "Literals", literal: stringSlice(recipe.Literals)})
	}
	if recipe.SpacingScale {
		literal.fields = append(literal.fields, goField{key: "SpacingScale", text: "true"})
	}
	if len(recipe.Namespaces) > 0 {
		literal.fields = append(literal.fields,
			goField{key: "Namespaces", literal: stringSlice(recipe.Namespaces)})
	}
	if recipe.Fractions {
		literal.fields = append(literal.fields, goField{key: "Fractions", text: "true"})
	}
	if recipe.HasDefault {
		literal.fields = append(literal.fields, goField{key: "HasDefault", text: "true"})
	}
	if recipe.DefaultWhenThemeKey != "" {
		literal.fields = append(literal.fields,
			goField{key: "DefaultWhenThemeKey", text: strconv.Quote(recipe.DefaultWhenThemeKey)})
	}
	return literal
}

// stringSlice is a []string literal of values.
func stringSlice(values []string) goLiteral {
	literal := goLiteral{typeName: "[]string"}
	for _, value := range values {
		literal.values = append(literal.values, strconv.Quote(value))
	}
	return literal
}

func fail(format string, arguments ...any) {
	// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
	fmt.Fprintf(os.Stderr, "generate_suggestions: "+format+"\n", arguments...)
	os.Exit(1)
}
