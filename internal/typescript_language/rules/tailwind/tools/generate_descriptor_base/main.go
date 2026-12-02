// Command generate_descriptor_base prints the framework-invariant half of the descriptor table
// into shipped Go, so a design system can be given a descriptor Table without a checked-in fixture.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_descriptor_base \
//	    -input <table.json> [-input <table.json> ...] \
//	    -context <context.json> [-context <context.json> ...] \
//	    -resolve-root <directory holding node_modules/tailwindcss> \
//	    -output <base_table.go> [-check]
//
// The inputs are what `internal/typescript_language/rules/tailwind/tools/generate_descriptors/extract.mjs --json` and
// `internal/typescript_language/rules/tailwind/tools/generate_descriptor_table/context.mjs` write, one pair per design
// system. Several pairs are accepted and at least two are required, because this command's entire job is to separate
// what is a fact about Tailwind from what is a fact about one repository, and a single extraction cannot tell those
// apart. With one input every per-repository token looks invariant.
//
// # Why this command exists, when generate_descriptor_table already prints a whole table
//
// That command prints the table for one repository, namespaces included, and its own doc comment
// says the result must not be checked in: `Namespaces` and `KeysByNamespace` come from that
// repository's `@theme`, so a committed copy reports one repository's tokens as facts about
// Tailwind. That is correct, and it left the shipped code with no way to build a Table at all. The
// only two constructions in the tree were in tests, both assembled from untracked fixtures, so
// `Table.Lookup` answered the `{order, count}` half of the class-order sort and nothing outside a
// test could build the thing that answers it.
//
// So the table is split along the seam the measurement found rather than committed whole.
//
// # The seam, measured across three design systems
//
// Generating against ~/Projects/ahra and ~/Projects/connected/www-connected-app produces
// byte-identical `roots` arrays, which is the observation already on the record. It is not evidence
// of framework invariance: those two repositories share the Structure submodule, so they share its
// `@theme` and its `@utility` blocks, and the agreement is a shared dependency rather than a
// property of Tailwind. Measured against a third, synthetic design system that imports `tailwindcss`
// and declares only `--color-weird-*` and `--frobnicate-*`, 258 of 301 shared roots differ.
//
// Every one of those 258 differs **only** in the three namespace-keyed maps. With those removed,
// all three systems agree on every shared root: TypeList, ByType, ByLiteral, the fallbacks and the
// empties are identical, 0 differences over 327 and 301 shared roots respectively. So the descriptor
// model's shape is invariant and the namespace axis is not, which is what this command's split
// encodes.
//
// That third system is `testdata/independent_theme.css`, checked in beside this file so the
// measurement is reproducible rather than a claim about a directory that no longer exists. Its own
// comment says how to generate the pair from it.
//
// The namespace axis then splits again, and this is the part that makes composing it live exact
// rather than approximate. Over 1,425 namespace buckets across the three systems, every bucket is
// one of exactly two things and there are no others:
//
//   - **399 buckets consumed by the root**, keyed on one of 14 namespaces (`--color`, `--font`,
//     `--text`, `--leading` and their kin), which read identically in all three systems. A fact
//     about Tailwind, printed here.
//   - **1,026 buckets the root does not consume**, every one of which reads *exactly* its axis's
//     `@none` bucket. A namespace a root ignores does not produce a reading of its own; the value
//     falls through the bare-value precedence to the `@none` step. Derivable at run time from the
//     theme's own namespace list, so it is not printed.
//
// Zero violations. That is why a repository declaring `--color-weird` gets `border-weird-1` right
// without this file knowing the token exists: `border` does not consume `--color-weird`, so the
// bucket equals `@none`, and `@none` is already here. It is also why the split is not merely a size
// optimisation: the 1,026 are not omitted because they compress well, they are omitted because
// storing them would be storing one repository's token names.
//
// # What is deliberately not printed
//
// `Namespaces`, `KeysByNamespace` and the repository's own `@utility` statics. All three are read
// off the live design system by `NewTable` in descriptor_live.go. `PropertyOrder` is not printed
// either: `property_order_table.go` already ships it, measured identical across all three systems,
// and a second copy is a second thing to drift.
//
// `PerDeclaration` is not printed. It is derived from the repository's own `@utility` blocks, and
// while both corpus repositories report the same 18 roots, they report them because they share the
// Structure submodule that declares them. Deriving it live is the only answer that is right for a
// repository this command never saw.
//
// # Which rows are printed
//
// Only the roots whose reading a row gives. Table.Lookup asks the ported registration tables first
// (FrameworkFunctionalUtilities and FrameworkMultiDeclarationUtilities), and a row is read only when they
// decline, so a row the registrations answer in full is a second copy of an answer. A root no registration
// routes keeps its row, a negative root a registration routes keeps none, and a routed positive root keeps
// its row while some class of it is answered by the row alone: kept_rows.go writes a class for each cell of
// the row, asks Tailwind through compiles.mjs which of them it compiles, and looks each compiled one up on
// the independent theme with the row and without it. This is be8a13a99's shrink measured on every run
// rather than done once by hand. Its first run dropped seven of the 78 rows be8a13a99 kept, routed roots that
// commit had no fixture to measure and whose rows the registrations answer in full: bg-position, bg-size,
// flex-grow, flex-shrink, font-features, mask-position and mask-size.
//
// # -check
//
// `-check` generates both files the same way, measurement included, and compares each with the file on
// disk byte for byte rather than writing it. A row whose text differs is named, and so is a row the
// measurement now keeps that the committed file lacks or one it holds that the measurement drops, so a
// regeneration that would move a row says which row; a difference outside the rows names its first line.
//
// # The committed inputs
//
// Two of cohere's themes, the public theme first and the independent theme beside this file, run from the
// repository root, R being any directory whose node_modules holds tailwindcss 4.3.3. The public pair is the
// committed oracle, which oracle_systems_test.go says how to regenerate. Its table is kept as plain parts under
// 50 KB (#7nf1r8v), so its -input names the parts directory: an -input or -context that is a directory is read
// through recorded.Join, and a file as it is.
//
//	T=internal/typescript_language/rules/tailwind/tools
//	D=internal/typescript_language/rules/tailwind/collapse/testdata
//	I=$T/generate_descriptor_base/testdata/independent_theme.css
//	node $T/generate_descriptors/extract.mjs $I --json independent.json --resolve-root $R --no-corpus > /dev/null
//	node $T/generate_descriptor_table/context.mjs $I --resolve-root $R > independent-context.json
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_descriptor_base \
//	    -input $D/descriptor_table_public -context $D/descriptor_context_public.json \
//	    -input independent.json -context independent-context.json -resolve-root $R \
//	    -output internal/typescript_language/rules/tailwind/collapse/descriptor_base_table.go [-check]
//
// The planted theme, collapse/testdata/planted_repository/styles/theme.css, is refused as a third input.
// Its `--breakpoint-tablet` and `--breakpoint-desk` are a legitimate theme shape, custom breakpoints, and
// they give `max-w-screen` a `--breakpoint` reading on every axis that is neither shared by the other
// systems nor its axis's `@none`, so the split this file encodes does not hold. The run prints each of the
// first three on one line, wrapped here at the house's limit:
//
//	generate_descriptor_base: max-w-screen Absent namespace "--breakpoint" reads 1:46,, which is
//	    neither shared by every system nor equal to its axis @none (nil)
//	generate_descriptor_base: max-w-screen Alpha namespace "--breakpoint" reads 1:46,, which is
//	    neither shared by every system nor equal to its axis @none (nil)
//	generate_descriptor_base: max-w-screen Themed namespace "--breakpoint" reads 1:46,, which is
//	    neither shared by every system nor equal to its axis @none (nil)
//	generate_descriptor_base: 3 namespace buckets fit neither half of the split; refusing to generate
//
// Node is required to produce the inputs and to say which classes compile, and never to use the result.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// rowsFileName is the file baseDescriptors is written to, beside the table, so neither file passes the house's
// limit on lines.
const rowsFileName = "descriptor_base_rows_table.go"

// reading is the extractor's `{order, count}`, and a JSON null is a reading that does not exist.
type reading struct {
	Order []int `json:"order"`
	Count int   `json:"count"`
}

type rootEntry struct {
	Root                                 string              `json:"root"`
	TypeList                             []string            `json:"typeList"`
	ReadingByType                        map[string]*reading `json:"readingByType"`
	Fallback                             *reading            `json:"fallback"`
	ReadingByNamespace                   map[string]*reading `json:"readingByNamespace"`
	ReadingByLiteral                     map[string]*reading `json:"readingByLiteral"`
	Empty                                *reading            `json:"empty"`
	EmptyWithModifier                    *reading            `json:"emptyWithModifier"`
	EmptyWithThemedModifier              *reading            `json:"emptyWithThemedModifier"`
	ReadingByTypeWithModifier            map[string]*reading `json:"readingByTypeWithModifier"`
	FallbackWithModifier                 *reading            `json:"fallbackWithModifier"`
	ReadingByNamespaceWithModifier       map[string]*reading `json:"readingByNamespaceWithModifier"`
	ReadingByTypeWithThemedModifier      map[string]*reading `json:"readingByTypeWithThemedModifier"`
	FallbackWithThemedModifier           *reading            `json:"fallbackWithThemedModifier"`
	ReadingByNamespaceWithThemedModifier map[string]*reading `json:"readingByNamespaceWithThemedModifier"`
}

type extractedTable struct {
	TailwindVersion string              `json:"tailwindVersion"`
	EntryPoint      string              `json:"entryPoint"`
	Roots           []rootEntry         `json:"roots"`
	Statics         map[string]*reading `json:"statics"`
}

type extractedContext struct {
	TailwindVersion string              `json:"tailwindVersion"`
	Namespaces      []string            `json:"namespaces"`
	KeysByNamespace map[string][]string `json:"keysByNamespace"`
	PropertyOrder   []string            `json:"propertyOrder"`
	UnlistedStatics map[string]*reading `json:"unlistedStatics"`
}

// system is one design system's pair of extractions.
type system struct {
	table   extractedTable
	context extractedContext
}

func main() {
	var inputPaths pathList
	var contextPaths pathList
	flag.Var(
		&inputPaths,
		"input",
		"path to a JSON file written by generate_descriptors/extract.mjs --json, or a directory of its parts; repeatable",
	)
	flag.Var(
		&contextPaths,
		"context",
		"path to a JSON file written by context.mjs, in the same order as -input; repeatable",
	)
	outputPath := flag.String(
		"output",
		"",
		"path to write the generated table to; its rows are written beside it, to "+rowsFileName,
	)
	packageName := flag.String("package", "tailwind", "package clause of the generated file")
	resolveRoot := flag.String(
		"resolve-root",
		"",
		"directory holding node_modules/tailwindcss, the engine that says which measured shapes compile",
	)
	explain := flag.Bool("explain", false, "print each dropped row's compiled shapes and both answers to each")
	check := flag.Bool("check", false, "regenerate and fail if either file on disk differs, instead of writing them")
	flag.Parse()

	if len(inputPaths) == 0 || *outputPath == "" || *resolveRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "generate_descriptor_base: -input, -output and -resolve-root are required")
		os.Exit(2)
	}
	if len(inputPaths) != len(contextPaths) {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_descriptor_base: %d -input and %d -context; they pair up one to one\n",
			len(inputPaths), len(contextPaths))
		os.Exit(2)
	}
	// Two is the minimum that can tell a fact about Tailwind from a fact about one repository. With
	// one extraction every per-repository token looks invariant, and this command would print them
	// as framework facts, which is precisely the bug the port exists to remove.
	if len(inputPaths) < 2 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(
			os.Stderr,
			"generate_descriptor_base: at least two design systems are required; one cannot separate the framework from a repository",
		)
		os.Exit(2)
	}

	systems := make([]system, 0, len(inputPaths))
	for index := range inputPaths {
		var loaded system
		readJson(inputPaths[index], &loaded.table)
		readJson(contextPaths[index], &loaded.context)
		if len(loaded.table.Roots) == 0 || len(loaded.table.Statics) == 0 || loaded.table.TailwindVersion == "" {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(
				os.Stderr,
				"generate_descriptor_base: %s looks empty (%d roots, %d statics, version %q); refusing to generate\n",
				inputPaths[index],
				len(loaded.table.Roots),
				len(loaded.table.Statics),
				loaded.table.TailwindVersion,
			)
			os.Exit(3)
		}
		if loaded.context.TailwindVersion != loaded.table.TailwindVersion {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(
				os.Stderr,
				"generate_descriptor_base: %s is Tailwind %s and %s is Tailwind %s; refusing to generate\n",
				inputPaths[index],
				loaded.table.TailwindVersion,
				contextPaths[index],
				loaded.context.TailwindVersion,
			)
			os.Exit(3)
		}
		if loaded.table.TailwindVersion != systems0Version(systems) && len(systems) > 0 {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(
				os.Stderr,
				"generate_descriptor_base: %s is Tailwind %s and an earlier input is Tailwind %s; refusing to mix Tailwind versions\n",
				inputPaths[index],
				loaded.table.TailwindVersion,
				systems0Version(systems),
			)
			os.Exit(3)
		}
		systems = append(systems, loaded)
	}

	generated, generatedRows, stats := generate(systems, *packageName, *resolveRoot, filepath.Base(*outputPath))

	// The rows are written beside the table, in the file the table's header names.
	var formatted []byte
	stale := false
	for _, file := range []struct {
		path   string
		source []byte
	}{
		{*outputPath, generated},
		{filepath.Join(filepath.Dir(*outputPath), rowsFileName), generatedRows},
	} {
		formattedFile, sourceError := format.Source(file.source)
		if sourceError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "generate_descriptor_base: %s does not parse: %v\n", file.path, sourceError)
			os.Exit(1)
		}
		if *check {
			committed, readError := os.ReadFile(file.path)
			if readError != nil {
				// Ignored: stderr is the last place left to say it, and the exit code says it either way.
				fmt.Fprintf(os.Stderr, "generate_descriptor_base: reading %s to check it: %v\n", file.path, readError)
				os.Exit(1)
			}
			if !bytes.Equal(committed, formattedFile) {
				reportStale(file.path, committed, formattedFile)
				stale = true
			}
			continue
		}
		if writeError := os.WriteFile(file.path, formattedFile, 0o644); writeError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "generate_descriptor_base: writing output: %v\n", writeError)
			os.Exit(1)
		}
		formatted = append(formatted, formattedFile...)
	}
	if *check {
		if stale {
			os.Exit(1)
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_descriptor_base: %s and %s are current: %d kept rows of %d roots\n",
			*outputPath, rowsFileName, stats.rowsKept, stats.roots)
		return
	}

	// Printed on every run. The counts below are the measurement this file's shape rests on, so a
	// future extraction that moves them says so out loud rather than silently printing a table with
	// a different meaning.
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Printf(
		"generate_descriptor_base: %d design systems, %d roots invariant across all of them (%d dropped as not shared)\n",
		len(systems),
		stats.roots,
		stats.rootsDropped,
	)
	// Ignored: the rest of the same summary, which changes nothing already written.
	fmt.Printf(
		"  namespace buckets: %d consumed identically by every system, %d equal to their axis @none and derived live, %d violations\n",
		stats.consumedBuckets,
		stats.noneBuckets,
		stats.violations,
	)
	// Ignored: the rest of the same summary, which changes nothing already written.
	fmt.Printf("  %d framework namespaces, %d statics invariant (%d dropped as repository-specific)\n",
		stats.frameworkNamespaces, stats.statics, stats.staticsDropped)
	// Ignored: the rest of the same summary, which changes nothing already written.
	fmt.Printf("  readings %d interned, output %s\n", stats.distinctReadings, humanSize(len(formatted)))
	// Ignored: the rest of the same summary, which changes nothing already written.
	fmt.Printf("  %d rows kept of %d shared roots\n", stats.rowsKept, stats.roots)
	for _, root := range sortedKeys(stats.measurements) {
		measurement := stats.measurements[root]
		if measurement.keepingShape != "" {
			// Ignored: the rest of the same summary, which changes nothing already written.
			fmt.Printf("    %s keeps its row: Tailwind compiles %s, and the row alone answers it\n", root,
				measurement.keepingShape)
			continue
		}
		if !*explain {
			continue
		}
		// Ignored: the rest of the same summary, which changes nothing already written.
		fmt.Printf("    %s drops its row, the registration answering each of its %d compiled shapes as the row does:\n",
			root, len(measurement.shapes))
		for _, shape := range measurement.shapes {
			// Ignored: the rest of the same summary, which changes nothing already written.
			fmt.Printf("      %s: row %s, registration %s\n", shape.className, shape.withRow, shape.registration)
		}
	}
}

func systems0Version(systems []system) string {
	if len(systems) == 0 {
		return ""
	}
	return systems[0].table.TailwindVersion
}

// readJson decodes the JSON at path into into, exiting on any failure. A path naming a directory is a
// document kept as plain parts (#7nf1r8v), as the committed public table is, and is read through
// recorded.Join, which refuses a part missing, a stray part or a compressed one by name.
func readJson[Target any](path string, into *Target) {
	raw, readError := readDocument(path)
	if readError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_descriptor_base: reading %s: %v\n", path, readError)
		os.Exit(1)
	}
	if decodeError := json.Unmarshal(raw, into); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_descriptor_base: parsing %s: %v\n", path, decodeError)
		os.Exit(1)
	}
}

// readDocument is the JSON document at path: the file itself, or the parts joined when path is a
// directory.
func readDocument(path string) ([]byte, error) {
	information, statError := os.Stat(path)
	if statError != nil {
		return nil, statError
	}
	if information.IsDir() {
		return recorded.Join(path)
	}
	return os.ReadFile(path)
}

type generationStats struct {
	roots               int
	rootsDropped        int
	consumedBuckets     int
	noneBuckets         int
	violations          int
	frameworkNamespaces int
	statics             int
	staticsDropped      int
	distinctReadings    int
	// rowsKept is how many shared roots keep their row in baseDescriptors (keptRows).
	rowsKept int
	// measurements is each measured root's account, which the summary prints.
	measurements map[string]rowMeasurement
}

// readingPool interns readings so that many buckets share one.
//
// Keyed on content rather than on pointer identity, because the extractor writes an independent
// object per bucket and the duplicates are only discoverable by value.
type readingPool struct {
	indexByKey map[string]int
	readings   []*reading
}

func newReadingPool() *readingPool { return &readingPool{indexByKey: make(map[string]int)} }

func (pool *readingPool) intern(value *reading) int {
	if value == nil {
		return -1
	}
	key := readingKey(value)
	if index, found := pool.indexByKey[key]; found {
		return index
	}
	index := len(pool.readings)
	pool.indexByKey[key] = index
	pool.readings = append(pool.readings, value)
	return index
}

func readingKey(value *reading) string {
	if value == nil {
		return "nil"
	}
	var builder strings.Builder
	fmt.Fprintf(&builder, "%d:", value.Count)
	for _, order := range value.Order {
		fmt.Fprintf(&builder, "%d,", order)
	}
	return builder.String()
}

// axisNames pairs the three modifier axes' JSON field groups with the Go field they print into.
type axisSelector struct {
	goName      string
	byType      func(*rootEntry) map[string]*reading
	byNamespace func(*rootEntry) map[string]*reading
	fallback    func(*rootEntry) *reading
	empty       func(*rootEntry) *reading
}

var axes = []axisSelector{
	{
		goName:      "Absent",
		byType:      func(entry *rootEntry) map[string]*reading { return entry.ReadingByType },
		byNamespace: func(entry *rootEntry) map[string]*reading { return entry.ReadingByNamespace },
		fallback:    func(entry *rootEntry) *reading { return entry.Fallback },
		empty:       func(entry *rootEntry) *reading { return entry.Empty },
	},
	{
		goName:      "Alpha",
		byType:      func(entry *rootEntry) map[string]*reading { return entry.ReadingByTypeWithModifier },
		byNamespace: func(entry *rootEntry) map[string]*reading { return entry.ReadingByNamespaceWithModifier },
		fallback:    func(entry *rootEntry) *reading { return entry.FallbackWithModifier },
		empty:       func(entry *rootEntry) *reading { return entry.EmptyWithModifier },
	},
	{
		goName:      "Themed",
		byType:      func(entry *rootEntry) map[string]*reading { return entry.ReadingByTypeWithThemedModifier },
		byNamespace: func(entry *rootEntry) map[string]*reading { return entry.ReadingByNamespaceWithThemedModifier },
		fallback:    func(entry *rootEntry) *reading { return entry.FallbackWithThemedModifier },
		empty:       func(entry *rootEntry) *reading { return entry.EmptyWithThemedModifier },
	},
}

// The two pseudo-namespaces, spelled here as the package spells them. They are not theme namespaces
// and are carried in the same maps because they occupy the same step of the bare-value precedence.
const (
	namespaceColorKeyword = "@colorKeyword"
	namespaceNone         = "@none"
)

// unseenRepositorySection is the header's account of what cohere answers on a repository it has never seen, a
// comment of its own between the header and the package clause, as #twany wrote it.
var unseenRepositorySection = []string{
	"// # What `cohere` answers on a repository it has never seen, and what it does not",
	"//",
	"// The question `#twany` asked, answered at the end of that tree rather than left in commit messages.",
	"// Measured against",
	"// `internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/testdata/independent_theme.css`, a",
	"// design system sharing no submodule with either corpus repository.",
	"//",
	"// Answered correctly on an arbitrary repository:",
	"//",
	"//   - What a class declares. `no-conflicting-classes` computes it from the ported handle bodies",
	"//     rather than reading `RootDeclaredProperties`, which knew only the repository it was generated",
	"//     from. The two roots that file declares were 2 of 2 invisible when `#twany` opened and are 2 of",
	"//     2 answered now.",
	"//   - Whether two utilities of one root layer or overwrite. Computed from two emissions rather than",
	"//     read from `ComposingRoots`, 81 of that table's 82 rows reproduced before it was deleted.",
	"//   - Whether a value names a colour. Asked of the theme in front of the linter, which is what",
	"//     upstream does; the generated `ColorNames` was missing three keys www-connected-app declares.",
	"//   - The selector a utility lands under, read off the nested rule its handle body emits.",
	"//   - Whether a class resolves at all. `no-unknown-classes` asks the resolution pipeline, so a root",
	"//     that exists with a value that does not is reported.",
	"//",
	"// Not answered, and the honest statement of it:",
	"//",
	"//   - A repository `@utility` root's reading. `synthetic-fn-small` parses and its value resolves,",
	"//     and `Table.Lookup` declines it, because a measured row needs Tailwind and nothing in shipped",
	"//     Go can probe 527 value shapes. `addRepositoryFunctionalRoots` makes that an explicit decline",
	"//     rather than a wrong answer, and the `@utility` evaluator answers it instead. Measured:",
	"//     declining moves 180 fixture cases from answered to declined and every one is recoverable.",
	"//   - The 18 `PerDeclaration` roots, where a value can satisfy several resolution paths at once so",
	"//     no row can answer them. That is #4f04x54 and is unchanged by this tree.",
	"//   - This file's own rows. `baseDescriptors` stays because `InferDataType` returns the first match",
	"//     in `TypeList` and the order decides which cell a class lands in: `bg` infers `3px` as a",
	"//     position and `border` as a length. The readings in these rows are redundant, measured at 396",
	"//     of 399 cells agreeing with the emitters, and the type lists are not.",
	"//",
	"// So the claim is: every question a generated table used to answer for one repository is now",
	"// computed for the repository in front of the linter, and the two things still read from a table are",
	"// Tailwind's own data and a set of ordered type lists that no emitter can rank.",
}

func generate(systems []system, packageName string, resolveRoot string,
	tableName string) ([]byte, []byte, generationStats) {
	stats := generationStats{}
	pool := newReadingPool()

	// Only roots every system registers. A root one system has and another does not is a repository
	// `@utility` block, which the live evaluator answers rather than this table.
	rootIndex := make([]map[string]*rootEntry, len(systems))
	for index := range systems {
		rootIndex[index] = make(map[string]*rootEntry, len(systems[index].table.Roots))
		for entryIndex := range systems[index].table.Roots {
			entry := &systems[index].table.Roots[entryIndex]
			rootIndex[index][entry.Root] = entry
		}
	}
	sharedRoots := make([]string, 0, len(rootIndex[0]))
	for root := range rootIndex[0] {
		shared := true
		for index := 1; index < len(rootIndex); index++ {
			if _, found := rootIndex[index][root]; !found {
				shared = false
				break
			}
		}
		if shared {
			sharedRoots = append(sharedRoots, root)
			continue
		}
		stats.rootsDropped++
	}
	sort.Strings(sharedRoots)

	// The framework namespaces: those a root consumes identically in every system. Collected before
	// anything is printed, because the same set decides which buckets are kept and is itself emitted
	// so the live constructor can tell a consumed namespace from one it must derive.
	frameworkNamespaces := map[string]bool{}
	for _, root := range sharedRoots {
		for _, axis := range axes {
			maps := make([]map[string]*reading, len(systems))
			for index := range systems {
				maps[index] = axis.byNamespace(rootIndex[index][root])
			}
			for key, value := range maps[0] {
				if key == namespaceColorKeyword || key == namespaceNone {
					continue
				}
				if sameEverywhere(maps, key, value) {
					frameworkNamespaces[key] = true
				}
			}
		}
	}

	// The invariance check, run rather than asserted. Every namespace bucket in every system must be
	// either consumed identically everywhere or exactly equal to its axis's `@none`; a bucket that is
	// neither is a namespace whose reading this file cannot print and the live constructor cannot
	// derive, so it is counted and reported rather than silently dropped.
	for _, root := range sharedRoots {
		for _, axis := range axes {
			for index := range systems {
				entry := rootIndex[index][root]
				namespaceMap := axis.byNamespace(entry)
				noneReading := namespaceMap[namespaceNone]
				maps := make([]map[string]*reading, len(systems))
				for other := range systems {
					maps[other] = axis.byNamespace(rootIndex[other][root])
				}
				for key, value := range namespaceMap {
					if key == namespaceColorKeyword || key == namespaceNone {
						continue
					}
					switch {
					case sameEverywhere(maps, key, value):
						stats.consumedBuckets++
					case readingKey(value) == readingKey(noneReading):
						stats.noneBuckets++
					default:
						stats.violations++
						// Ignored: each violation is told on the way to the refusal below, whose exit code says it
						// either way.
						fmt.Fprintf(os.Stderr,
							"generate_descriptor_base: %s %s namespace %q reads %s, which is neither shared by every system nor equal to its axis @none (%s)\n",
							root, axis.goName, key, readingKey(value), readingKey(noneReading))
					}
				}
			}
		}
	}
	// A violation means the two-way split this file encodes does not hold on these inputs, so the
	// generated table would be wrong in a way no test names. Refuse rather than print it.
	if stats.violations > 0 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(
			os.Stderr,
			"generate_descriptor_base: %d namespace buckets fit neither half of the split; refusing to generate\n",
			stats.violations,
		)
		os.Exit(4)
	}

	stats.roots = len(sharedRoots)
	stats.frameworkNamespaces = len(frameworkNamespaces)

	kept, measurements, measureError := keptRows(sharedRoots, rootIndex[0], frameworkNamespaces, resolveRoot,
		systems[0].table.TailwindVersion)
	if measureError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_descriptor_base: measuring the rows: %v\n", measureError)
		os.Exit(1)
	}
	stats.rowsKept = len(kept)
	stats.measurements = measurements

	// Every shared root's readings are interned, printed or not, so an index names the same reading whichever
	// rows a run keeps, and a row reads the same in every regeneration that keeps it.
	var rootsBuffer bytes.Buffer
	for _, root := range sharedRoots {
		var rowBuffer bytes.Buffer
		writeDescriptor(&rowBuffer, rootIndex[0][root], frameworkNamespaces, pool)
		if kept[root] {
			rootsBuffer.Write(rowBuffer.Bytes())
		}
	}

	// Statics every system agrees on, by name and by reading. A static one system has and another
	// does not is a repository `@utility` block: ahra declares `markdown-content` and `typing-dots`
	// and www-connected-app declares neither, which is exactly the pair this drops.
	staticSets := make([]map[string]*reading, len(systems))
	for index := range systems {
		staticSets[index] = make(map[string]*reading, len(systems[index].table.Statics))
		for name, value := range systems[index].context.UnlistedStatics {
			staticSets[index][name] = value
		}
		// The registry wins a collision with the probe, since it is the measured source.
		for name, value := range systems[index].table.Statics {
			staticSets[index][name] = value
		}
	}
	staticNames := make([]string, 0, len(staticSets[0]))
	for name, value := range staticSets[0] {
		if value == nil {
			continue
		}
		shared := true
		for index := 1; index < len(staticSets); index++ {
			other, found := staticSets[index][name]
			if !found || other == nil || readingKey(other) != readingKey(value) {
				shared = false
				break
			}
		}
		if shared {
			staticNames = append(staticNames, name)
			continue
		}
		stats.staticsDropped++
	}
	sort.Strings(staticNames)
	stats.statics = len(staticNames)

	var staticsBuffer bytes.Buffer
	for _, name := range staticNames {
		fmt.Fprintf(&staticsBuffer, "\t%q: baseReadings[%d],\n", name, pool.intern(staticSets[0][name]))
	}

	stats.distinctReadings = len(pool.readings)

	var body bytes.Buffer
	sources := make([]string, 0, len(systems))
	for index := range systems {
		sources = append(sources, jsonPathComment(systems[index].table.EntryPoint))
	}
	fmt.Fprintf(
		&body,
		`// Code generated by internal/typescript_language/rules/tailwind/tools/generate_descriptor_base. DO NOT EDIT.
//
// Generated against Tailwind %s from %d design systems: %s.
//
// This is the half of the descriptor table that is a fact about Tailwind rather than about any one
// repository, and it is checked in because it was measured to be invariant rather than assumed to
// be. The other half, which theme namespaces exist, which keys are in them, and the repository's own
// `+"`@utility`"+` blocks, is read off the live design system by NewTable in table_descriptor_live.go.
//
// The seam is measured, and the measurement is the reason the split is exactly here:
//
//   - %d roots registered by every system, agreeing on TypeList, ByType, ByLiteral, the fallbacks
//     and the empties. Against a synthetic third system sharing no submodule with the corpus
//     repositories, 258 of 301 shared roots differ, and every one of them differs *only* in its
//     namespace maps.
//   - %d namespace buckets consumed identically by every system, keyed on the %d namespaces below.
//     Printed here.
//   - %d namespace buckets that read exactly their axis's `+"`@none`"+`. A namespace a root does not
//     consume produces no reading of its own; the value falls through the bare-value precedence to
//     the `+"`@none`"+` step, which is already in this file. Derived live, never printed, because
//     printing them would be printing one repository's token names.
//
// Zero buckets fell outside those two cases. The generator re-runs that check on every invocation
// and exits rather than printing a table if any bucket does, so this comment cannot quietly go stale.
//
// Regenerate with:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_descriptor_base \
//	    -input <a.json> -context <a-context.json> \
//	    -input <b.json> -context <b-context.json> \
//	    -resolve-root <directory holding node_modules/tailwindcss> \
//	    -output internal/typescript_language/rules/tailwind/collapse/descriptor_base_table.go [-check]

%s
package %s

// baseReadings holds every distinct reading in the invariant table exactly once.
//
// Readings are immutable and shared; nothing in the port writes to one. NewTable copies no reading
// out of this array, it points at them, which is what keeps building a table per run cheap.
var baseReadings = []Reading{
`,
		systems[0].table.TailwindVersion,
		len(systems),
		strings.Join(sources, ", "),
		stats.roots,
		stats.consumedBuckets,
		stats.frameworkNamespaces,
		stats.noneBuckets,
		strings.Join(unseenRepositorySection, "\n")+"\n",
		packageName,
	)

	for _, value := range pool.readings {
		if len(value.Order) == 0 {
			fmt.Fprintf(&body, "\t{Count: %d},\n", value.Count)
			continue
		}
		orderParts := make([]string, len(value.Order))
		for index, order := range value.Order {
			orderParts[index] = fmt.Sprint(order)
		}
		fmt.Fprintf(&body, "\t{Order: []int{%s}, Count: %d},\n", strings.Join(orderParts, ", "), value.Count)
	}
	fmt.Fprintf(&body, "}\n\n")

	fmt.Fprintf(&body, `// BaseTailwindVersion is the Tailwind version this file was generated against.
//
// Carried so a table built against an upgraded tailwindcss is a loud failure rather than a subtly
// wrong sort. NewTable compares it with the live design system's version.
const BaseTailwindVersion = %q

// FrameworkNamespaces is the set of theme namespaces a utility root actually consumes.
//
// %d of them, and every one is a namespace Tailwind itself defines. Its job is to let NewTable tell
// the two kinds of namespace apart: a namespace in this set has its reading printed per root below,
// and a namespace outside it reads its axis's `+"`@none`"+` on every root, whatever the repository
// chose to call it.
//
// It is emitted rather than inferred from the descriptors because "absent from every descriptor" and
// "consumed but reading like @none" are different facts that happen to look alike in the printed
// table, and only the generator, holding several systems at once, can tell them apart.
var FrameworkNamespaces = map[string]bool{
`, systems[0].table.TailwindVersion, stats.frameworkNamespaces)
	frameworkNames := make([]string, 0, len(frameworkNamespaces))
	for name := range frameworkNamespaces {
		frameworkNames = append(frameworkNames, name)
	}
	sort.Strings(frameworkNames)
	for _, name := range frameworkNames {
		fmt.Fprintf(&body, "\t%q: true,\n", name)
	}
	fmt.Fprintf(&body, "}\n\n")

	fmt.Fprintf(&body, `// baseStatics is every static utility whose reading is a fact about Tailwind.
//
// %d of them. A static one system registers and another does not is a repository `+"`@utility`"+`
// block (ahra declares `+"`markdown-content` and `typing-dots`"+`, and www-connected-app declares
// neither), and NewTable adds those from the live evaluator rather than this file carrying one
// repository's utilities as framework facts.
var baseStatics = map[string]Reading{
`, stats.statics)
	body.Write(staticsBuffer.Bytes())
	fmt.Fprintf(&body, "}\n\n")

	var rows bytes.Buffer
	fmt.Fprintf(
		&rows,
		`// Code generated by internal/typescript_language/rules/tailwind/tools/generate_descriptor_base. DO NOT EDIT.
//
// The rows of the descriptor table %s's header describes, in a file of their own so each of the
// two stays within the house's limit on lines.

package %s

`,
		tableName,
		packageName,
	)
	fmt.Fprintf(&rows, `// baseDescriptors is every functional root whose reading a row gives, keyed by root.
//
// %d of the %d roots every system registers. A root no registration table routes keeps its row, and a
// routed one keeps it while Tailwind compiles a class of it that the row alone answers, which the
// generator measures on every run. The namespace maps hold only the framework namespaces plus the two
// pseudo-namespaces; NewTable adds nothing to them and instead consults FrameworkNamespaces to decide
// whether a theme namespace the repository declared reads here or falls through to `+"`@none`"+`.
var baseDescriptors = map[string]*Descriptor{
`, stats.rowsKept, stats.roots)
	rows.Write(rootsBuffer.Bytes())
	fmt.Fprintf(&rows, "}\n")

	return body.Bytes(), rows.Bytes(), stats
}

// sameEverywhere reports whether a namespace key holds the same reading in every system's map.
func sameEverywhere(maps []map[string]*reading, key string, value *reading) bool {
	for _, candidate := range maps {
		other, found := candidate[key]
		if !found || readingKey(other) != readingKey(value) {
			return false
		}
	}
	return true
}

// descriptorRows reads a generated file's baseDescriptors rows, each root's source text keyed by root, and
// reports whether the file holds them at all: the table does not, the rows file beside it does.
//
// Parsed rather than matched with a pattern, because a row is the unit -check names, and a pattern that
// miscounted a nested brace would name the wrong one.
func descriptorRows(source []byte) (map[string]string, bool, error) {
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "", source, parser.SkipObjectResolution)
	if parseError != nil {
		return nil, false, parseError
	}
	offset := func(position token.Pos) int { return fileSet.File(position).Offset(position) }
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.VAR {
			continue
		}
		for _, specification := range general.Specs {
			value, isValue := specification.(*ast.ValueSpec)
			if !isValue || len(value.Names) != 1 || value.Names[0].Name != "baseDescriptors" || len(value.Values) != 1 {
				continue
			}
			literal, isLiteral := value.Values[0].(*ast.CompositeLit)
			if !isLiteral {
				return nil, false, errors.New("baseDescriptors is not a composite literal")
			}
			rows := make(map[string]string, len(literal.Elts))
			for _, element := range literal.Elts {
				pair, isPair := element.(*ast.KeyValueExpr)
				if !isPair {
					return nil, false, errors.New("a baseDescriptors element is not a key and a value")
				}
				key, isKey := pair.Key.(*ast.BasicLit)
				if !isKey || key.Kind != token.STRING {
					return nil, false, errors.New("a baseDescriptors key is not a string literal")
				}
				root, unquoteError := strconv.Unquote(key.Value)
				if unquoteError != nil {
					return nil, false, unquoteError
				}
				rows[root] = string(source[offset(pair.Pos()):offset(pair.End())])
			}
			return rows, true, nil
		}
	}
	return nil, false, nil
}

// reportStale names what differs between a committed file and this run's, row by row where it can.
//
// A row is the unit a reviewer acts on, so each row whose text differs is named, and each row only one side
// holds. When every row agrees, or the file holds none, the first differing line is named instead.
func reportStale(path string, committed, generated []byte) {
	// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
	fmt.Fprintf(os.Stderr, "generate_descriptor_base: %s is stale against these inputs.\n", path)
	committedRows, committedHolds, committedError := descriptorRows(committed)
	generatedRows, generatedHolds, generatedError := descriptorRows(generated)
	if committedError == nil && generatedError == nil && committedHolds && generatedHolds {
		named := 0
		for _, root := range sortedKeys(committedRows) {
			generatedRow, kept := generatedRows[root]
			switch {
			case !kept:
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintf(os.Stderr, "  the row %q is committed, and the measurement no longer keeps it\n", root)
				named++
			case generatedRow != committedRows[root]:
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintf(os.Stderr, "  the row %q reads differently\n", root)
				named++
			}
		}
		for _, root := range sortedKeys(generatedRows) {
			if _, committedRow := committedRows[root]; !committedRow {
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintf(os.Stderr, "  the row %q is kept by the measurement, and not committed\n", root)
				named++
			}
		}
		if named > 0 {
			return
		}
	}
	committedLines := strings.Split(string(committed), "\n")
	generatedLines := strings.Split(string(generated), "\n")
	for index := 0; index < len(committedLines) || index < len(generatedLines); index++ {
		var committedLine string
		var generatedLine string
		if index < len(committedLines) {
			committedLine = committedLines[index]
		}
		if index < len(generatedLines) {
			generatedLine = generatedLines[index]
		}
		if committedLine != generatedLine {
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintf(os.Stderr, "  line %d differs:\n    committed: %s\n    generated: %s\n",
				index+1, committedLine, generatedLine)
			return
		}
	}
}

// jsonPathComment names a design system without naming the machine it was generated on.
//
// The last three path segments are not enough on their own. Every corpus repository's stylesheet
// ends `_theme/styles/theme.css`, so three segments name two different systems identically, and a
// system generated from a temporary directory leaks a session-specific path into a checked-in file,
// which is what the first version of this table did, baking a scratchpad directory into line 3.
//
// So the repository directory is used where the path has the shape a repository has, and anything
// else is reported by shape rather than by location. A reader wants to know which systems were
// compared, and a path that differs per machine is a spurious diff on every regeneration.
func jsonPathComment(entryPoint string) string {
	if entryPoint == "" {
		return "an unnamed design system"
	}
	parts := strings.Split(entryPoint, "/")
	// A repository stylesheet at `<repository>/app/_theme/styles/theme.css` is named by its
	// repository, which is the segment a reader recognises.
	for index := len(parts) - 1; index > 0; index-- {
		if parts[index] == "app" || parts[index] == "src" {
			return parts[index-1]
		}
	}
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return entryPoint
}

func writeDescriptor(out *bytes.Buffer, entry *rootEntry, frameworkNamespaces map[string]bool, pool *readingPool) {
	fmt.Fprintf(out, "\t%q: {\n\t\tRoot: %q,\n", entry.Root, entry.Root)

	if len(entry.TypeList) > 0 {
		typeParts := make([]string, len(entry.TypeList))
		for index, typeName := range entry.TypeList {
			typeParts[index] = fmt.Sprintf("%q", typeName)
		}
		// The order is Tailwind's, recovered by topological sort from observation. Written out
		// verbatim and never sorted: InferDataType returns the first match.
		oneLine := "\t\tTypeList: []DataType{" + strings.Join(typeParts, ", ") + "},"
		// Two tabs and the rest of the line, which gofmt leaves as written.
		if 2*consistency_no_long_line.TabColumns+utf8.RuneCountInString(oneLine[2:]) <= consistency_no_long_line.Limit {
			fmt.Fprintf(out, "%s\n", oneLine)
		} else {
			// A list too wide for one line is filled across lines of its own, in the same order.
			out.WriteString("\t\tTypeList: []DataType{\n")
			line := ""
			for _, part := range typeParts {
				// Three tabs, the line so far, a space, the part and its comma.
				width := 3*consistency_no_long_line.TabColumns + utf8.RuneCountInString(line) + len(" ") +
					utf8.RuneCountInString(part) + len(",")
				if line != "" && width > consistency_no_long_line.Limit {
					fmt.Fprintf(out, "\t\t\t%s\n", line)
					line = ""
				}
				if line != "" {
					line += " "
				}
				line += part + ","
			}
			fmt.Fprintf(out, "\t\t\t%s\n\t\t},\n", line)
		}
	}

	writeStringReadingMap(out, "ByLiteral", "\t\t", entry.ReadingByLiteral, nil, nil, pool)

	for _, axis := range axes {
		writeAxis(out, axis, entry, frameworkNamespaces, pool)
	}

	fmt.Fprintf(out, "\t},\n")
}

func writeAxis(
	out *bytes.Buffer,
	axis axisSelector,
	entry *rootEntry,
	frameworkNamespaces map[string]bool,
	pool *readingPool,
) {
	fallback := axis.fallback(entry)
	empty := axis.empty(entry)

	var axisBuffer bytes.Buffer
	writeStringReadingMap(&axisBuffer, "ByType", "\t\t\t", axis.byType(entry), fallback, nil, pool)
	// Namespaces keep their fallback-equal entries: a miss here continues the bare-value precedence
	// to inference rather than ending at the fallback, so eliding one changes the answer. What is
	// filtered instead is which namespaces appear at all: the framework's, plus the two
	// pseudo-namespaces, and never a repository token.
	writeStringReadingMap(&axisBuffer, "ByNamespace", "\t\t\t", axis.byNamespace(entry), nil, frameworkNamespaces, pool)
	if fallback != nil {
		fmt.Fprintf(&axisBuffer, "\t\t\tFallback: baseReadings[%d],\n", pool.intern(fallback))
	}
	if empty != nil {
		fmt.Fprintf(&axisBuffer, "\t\t\tEmpty: &baseReadings[%d],\n", pool.intern(empty))
	}
	if axisBuffer.Len() == 0 {
		return
	}
	fmt.Fprintf(out, "\t\t%s: AxisReadings{\n", axis.goName)
	out.Write(axisBuffer.Bytes())
	fmt.Fprintf(out, "\t\t},\n")
}

// writeStringReadingMap emits one map, dropping entries equal to fallback and, when keep is
// non-nil, entries whose key is not in it.
//
// The fallback elision is safe exactly where a miss ends the lookup at the fallback, which is true
// of ByType and false of everything else, so ByNamespace and ByLiteral pass a nil fallback.
//
// The keep filter is the framework/repository seam, and it applies only to ByNamespace. The two
// pseudo-namespaces are always kept: `@colorKeyword` is Tailwind's own colour keywords and `@none`
// is the last step of the bare path, which is also the reading every unconsumed namespace takes.
func writeStringReadingMap(
	out *bytes.Buffer,
	name, indent string,
	entries map[string]*reading,
	fallback *reading,
	keep map[string]bool,
	pool *readingPool,
) {
	if len(entries) == 0 {
		return
	}
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var mapBuffer bytes.Buffer
	fallbackKey := readingKey(fallback)
	for _, key := range keys {
		value := entries[key]
		if value == nil {
			continue
		}
		if keep != nil && key != namespaceColorKeyword && key != namespaceNone && !keep[key] {
			continue
		}
		if fallback != nil && readingKey(value) == fallbackKey {
			continue
		}
		fmt.Fprintf(&mapBuffer, "\t%s%q: baseReadings[%d],\n", indent, key, pool.intern(value))
	}
	if mapBuffer.Len() == 0 {
		return
	}

	keyType := "string"
	if name == "ByType" {
		keyType = "DataType"
	}
	fmt.Fprintf(out, "%s%s: map[%s]Reading{\n", indent, name, keyType)
	out.Write(mapBuffer.Bytes())
	fmt.Fprintf(out, "%s},\n", indent)
}

func humanSize(size int) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}
