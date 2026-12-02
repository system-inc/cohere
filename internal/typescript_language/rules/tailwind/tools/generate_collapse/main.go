// Command generate_collapse regenerates the Tailwind collapse table from the installed Tailwind.
//
// Usage:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_collapse \
//	    -entry-point <theme.css> [-output <file.go>] [-check] \
//	    [-resolve-root <dir>] [-verify-invariance-against <theme.css>[:<resolve-root>]]
//
// # Which design system the committed tables come from
//
// The independent theme in tools/generate_descriptor_base/testdata, the generators' own design
// system, written in this repository to share no `@theme` with any consumer. The public theme under
// collapse/testdata says of itself that it is never an input to a generated table, so it is the
// second system the families are checked against rather than the first, and the planted repository's
// theme the third. No directory holds a `node_modules`, so `-resolve-root` names an installed
// tailwindcss for each:
//
//	testdata=internal/typescript_language/rules/tailwind/collapse/testdata
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_collapse \
//	    -entry-point \
//	      internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/testdata/independent_theme.css \
//	    -resolve-root <directory holding node_modules/tailwindcss> \
//	    -verify-invariance-against "$testdata/public_theme/theme.css:<the same directory>" \
//	    -verify-invariance-against "$testdata/planted_repository/styles/theme.css:<the same directory>" \
//	    [-check]
//
// The theme matters to more than the header. A consumer's theme puts its custom variants into
// VariantOrder: the committed table was once generated from one and held `group-dark:` and
// `peer-dark:`, which only a theme redeclaring `dark` registers, so `-check` failed on every machine
// that did not have that consumer's checkout.
//
// # The one invariance claim in this file, and how to re-measure it
//
// `CollapseFamilies` ships as a fact about Tailwind. VariantOrder beside it is a per-repository
// extraction, since a theme's custom variants take positions in it.
//
// That claim was first verified by generating against two consumer repositories and diffing to zero. The
// instrument could not support the conclusion: both import one shared stylesheet, so they share its
// `@theme` and `@utility` blocks and are one observation wearing two names. Re-measured against a
// system sharing nothing, the claim held: the same 44 families then, identical down to the value
// each was discovered at, across a registry differing by 25 functional roots and 7,850 probed
// pairs. `-verify-invariance-against` is that measurement made repeatable, and it refuses a second
// system whose registry matches the first, since two systems that cannot differ cannot detect a
// table that varies.
//
// It once held across the independent and public themes and failed on the planted one, which
// reported the 45 families of the day and twelve more, all `rounded-*` ones such as
// `rounded-b + rounded-bl => rounded-b` (#w6pn9wv). The planted theme's `--radius-chip` is 0.375rem,
// the value of Tailwind's own `--radius-md`, and the twelve were not the theme's. Tailwind absorbs
// `rounded-bl-md` into `rounded-b-md` on every theme, as it absorbs `pl-4` into `px-4`; the
// enumeration counted only a pair that invents a third class, and only on the planted theme is the
// survivor respelled, as `rounded-b-chip`, which sorts first and signs alike. So absorptions are
// families now, the survivor's root their output, and the three themes agree on 243.
//
// Two more things had to hold for that. Pairs are enumerated over the framework's own roots, read
// from a design system that is `@import 'tailwindcss'` alone: a repository's `@utility` roots absorb
// like any other, the public theme's `swell-*` absorbs `-swell-*`, and that is the repository's fact.
// And whether an absorption is a finding is the theme's, so it is not in the table: upstream reports
// one only where the survivor's spelling is neither input, and the rule asks the run's signatures.
//
// `-resolve-root` is what makes those paths work at all. Bare specifiers such as `tailwindcss`
// used to resolve from the entry point's own directory, which is correct for every repository and
// impossible for a design system checked in under testdata with no `node_modules` above it. The two
// are separate inputs now, defaulting to the old behaviour.
//
// The table it writes is what lets `enforce-canonical-classes` run in Go without a JavaScript runtime
// at lint time. Tailwind's own collapse logic is a signature-equivalence search over the whole
// utility registry, eight to ten thousand lines that change every minor release. Porting the search
// was rejected twice for that reason. Porting its answers is a different proposition: the framework's
// 315 functional roots pair 49,455 ways, of which 243 collapse, and the families are facts about
// roots rather than computations per class.
//
// The generator exists so that staleness is visible instead of silent. Today a Tailwind upgrade can
// change what collapses and nobody finds out, because the only way to notice is a finding that stops
// being reported. With a generated table, an upgrade produces a diff in a checked-in file, which a
// human reads in review. `-check` makes that a gate: it regenerates and fails if either committed
// table disagrees, so a version bump that changes the answers cannot land quietly.
//
// It writes two files, and `-check` covers both. `collapse_table.go` is what
// `enforce-canonical-classes` reads; `property_order_table.go` is what
// `enforce-consistent-class-order` reads. The check used to return before the second was rendered,
// so one generated file was gated and the other was written by every normal run and compared by
// nothing, under a message naming only the file it had actually read.
//
// Nothing invokes `-check` automatically yet. It is a manual gate, which is worth knowing before
// trusting that an upgrade would have been caught.
//
// Node is required to run it and never to use the result. The enumeration asks the real Tailwind
// Tailwind, because a hand-maintained table is a guess and the guesses have been wrong: an earlier
// attempt enumerated from the classes this codebase happens to use and missed nine families.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
)

// enumeration is what enumerate.mjs reports.
type enumeration struct {
	TailwindVersion string   `json:"tailwindVersion"`
	EntryPoint      string   `json:"entryPoint"`
	FunctionalRoots int      `json:"functionalRoots"`
	StaticUtilities int      `json:"staticUtilities"`
	PairsProbed     int      `json:"pairsProbed"`
	Families        []family `json:"families"`
	// PhysicalOnlyFamilies collapse only with logicalToPhysical off. The table cannot say that, so a
	// run reporting one refuses to write rather than drop it.
	PhysicalOnlyFamilies []family `json:"physicalOnlyFamilies"`
	// The declared-property fields are gone along with the tables they printed.
	//
	// RootProperties, RootColorProperties, ClassProperties and StaticProperties fed
	// `no-conflicting-classes`'s four property tables until #mz0m6k8, which computes the answer from
	// the ported handle bodies instead. Decoding a field nothing prints is how a JSON producer and
	// its consumer drift without either one failing, so they are removed here as well as in
	// enumerate.mjs.
	UnreachableRoots []string `json:"unreachableRoots"`
	PropertyOrder    []string `json:"propertyOrder"`
	VariantOrder     []string `json:"variantOrder"`

	// VerifiedAgainst is the design systems CollapseFamilies was re-measured against on this run,
	// filled in by the Go side rather than read from the enumeration. Rendered into the generated
	// file so the header states what was checked instead of what someone believed.
	VerifiedAgainst []verifiedSystem `json:"-"`
}

// family is one collapse: two roots that merge into a third when everything else about them agrees.
type family struct {
	Inputs            []string `json:"inputs"`
	Output            string   `json:"output"`
	DiscoveredAtValue string   `json:"discoveredAtValue"`
	// RequiresLogicalToPhysical is true when the pair does not collapse to Output with the
	// canonicalizer's logicalToPhysical off, which is `enforce-canonical-classes`'s `logical: false`.
	RequiresLogicalToPhysical bool `json:"requiresLogicalToPhysical"`
}

// signature is one family as the invariance check and the difference report compare it.
func (family family) signature() string {
	logical := ""
	if family.RequiresLogicalToPhysical {
		logical = " (logical)"
	}
	return fmt.Sprintf(
		"%s => %s @ %s%s",
		strings.Join(family.Inputs, " + "),
		family.Output,
		family.DiscoveredAtValue,
		logical,
	)
}

// designSystemInput is one design system to enumerate: a CSS entry point, and where its bare
// specifiers resolve from.
//
// The two are separate because they stop coinciding for the file that matters. Written
// `<theme.css>` when the CSS sits inside the tree that installed Tailwind, and
// `<theme.css>:<resolve-root>` when it does not.
type designSystemInput struct {
	entryPoint  string
	resolveRoot string
}

// parseDesignSystemInput splits `<theme.css>[:<resolve-root>]`.
//
// Split on the last colon rather than the first, so an absolute Windows-style path or a directory
// with a colon in its name still names a file rather than a truncated one. A value with no colon is
// an entry point whose resolve root defaults to its own directory, which is every repository.
func parseDesignSystemInput(value string) designSystemInput {
	if index := strings.LastIndex(value, ":"); index > 0 {
		candidate := value[:index]
		if _, statError := os.Stat(candidate); statError == nil {
			return designSystemInput{entryPoint: candidate, resolveRoot: value[index+1:]}
		}
	}
	return designSystemInput{entryPoint: value}
}

// familySignature is the comparable form of the invariant table.
//
// Only the families, and deliberately not the rest of the enumeration. The header names the entry
// point and its registry's size, and `property_order_table.go`'s VariantOrder holds the theme's own
// custom variants, both repository facts by construction. Comparing whole files across two design
// systems would therefore always fail and would say nothing about the families. What is claimed
// invariant is what gets checked.
func familySignature(families []family) string {
	lines := make([]string, 0, len(families))
	for _, entry := range families {
		lines = append(lines, entry.signature())
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// verifiedSystem is one design system CollapseFamilies was re-measured against: its entry point, and its registry's
// size, written on a line of their own under it, since a path from the repository's root and its counts together
// pass the house's 120 columns.
type verifiedSystem struct {
	entryPoint string
	counts     string
}

// invarianceProvenance renders what the invariance claim was checked against, or says it was not.
//
// Written into the generated header rather than into a commit message, because the header is what a
// reader has in front of them when they decide whether to trust the table. The previous version of
// this file asserted invariance in prose that no run had produced, and a reader had no way to tell
// an asserted claim from a measured one. A run that skipped the check now says so in the file it
// wrote.
func invarianceProvenance(verifiedAgainst []verifiedSystem) string {
	if len(verifiedAgainst) == 0 {
		return `//
// This table was generated without the invariance check. Pass -verify-invariance-against with a
// design system that shares no submodule with the entry point, and the header will record it.
`
	}

	var buffer strings.Builder
	buffer.WriteString("//\n// CollapseFamilies re-measured on this run against:\n")
	for _, system := range verifiedAgainst {
		fmt.Fprintf(&buffer, "//\t%s\n//\t    %s\n", system.entryPoint, system.counts)
	}
	buffer.WriteString(
		"//\n// Identical families, down to the value each was discovered at and whether it needs logicalToPhysical.\n",
	)
	return buffer.String()
}

// differingFamilies names what the two systems disagree about, in both directions.
//
// Both directions, because a family present in one and absent in the other is the interesting case
// and a count alone cannot distinguish "two systems, one family each" from "one system, both".
func differingFamilies(left, right []family) []string {
	lines := func(families []family) map[string]bool {
		present := make(map[string]bool, len(families))
		for _, entry := range families {
			present[entry.signature()] = true
		}
		return present
	}
	inLeft, inRight := lines(left), lines(right)

	differences := make([]string, 0)
	for line := range inLeft {
		if !inRight[line] {
			differences = append(differences, "only in the first system:  "+line)
		}
	}
	for line := range inRight {
		if !inLeft[line] {
			differences = append(differences, "only in the second system: "+line)
		}
	}
	sort.Strings(differences)
	return differences
}

func main() {
	entryPoint := flag.String(
		"entry-point",
		"",
		"path to the Tailwind CSS entry point, such as app/_theme/styles/theme.css",
	)
	resolveRoot := flag.String(
		"resolve-root",
		"",
		"directory bare specifiers such as `tailwindcss` resolve from; defaults to the entry point's directory",
	)
	output := flag.String(
		"output",
		"internal/typescript_language/rules/tailwind/collapse/collapse_table.go",
		"where to write the generated table",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed table disagrees, instead of writing it")
	var invarianceInputs pathList
	flag.Var(
		&invarianceInputs,
		"verify-invariance-against",
		"a second design system, as `<theme.css>[:<resolve-root>]`, whose CollapseFamilies must match; repeatable",
	)
	flag.Parse()

	if *entryPoint == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "generate_collapse: -entry-point is required")
		// Ignored: the rest of the same message, and the same exit code says it either way.
		fmt.Fprintln(
			os.Stderr,
			"  example: go run ./internal/typescript_language/rules/tailwind/tools/generate_collapse -entry-point internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/testdata/independent_theme.css -resolve-root <directory holding node_modules/tailwindcss>",
		)
		os.Exit(2)
	}

	result, enumerateError := enumerate(*entryPoint, *resolveRoot)
	if enumerateError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_collapse: %v\n", enumerateError)
		os.Exit(1)
	}

	// A run that discovered nothing is the failure this generator is most likely to have, and it
	// produces a table that looks clean. `canonicalizeCandidates` returns its input unchanged when
	// called without `collapse: true`, so an options mistake enumerates zero families and writes an
	// empty table that no test would obviously reject.
	if len(result.Families) == 0 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "generate_collapse: Tailwind reported no collapse families at all.")
		// Ignored: the rest of the same message, and the same exit code says it either way.
		fmt.Fprintln(
			os.Stderr,
			"  That is almost certainly a broken enumeration rather than a Tailwind with no shorthands.",
		)
		// Ignored: the rest of the same message, and the same exit code says it either way.
		fmt.Fprintln(os.Stderr, "  Check that canonicalizeCandidates is being called with {collapse: true}.")
		os.Exit(1)
	}
	if len(result.PhysicalOnlyFamilies) > 0 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(
			os.Stderr,
			"generate_collapse: these pairs collapse only with logicalToPhysical off, which the table cannot record:",
		)
		for _, entry := range result.PhysicalOnlyFamilies {
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintf(os.Stderr, "  %s\n", entry.signature())
		}
		// Ignored: the rest of the same message, and the same exit code says it either way.
		fmt.Fprintln(os.Stderr, "  CollapseFamily needs a way to say so before this Tailwind can be enumerated.")
		os.Exit(1)
	}
	if result.FunctionalRoots < 100 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(
			os.Stderr,
			"generate_collapse: only %d functional roots discovered, which is too few to be the real registry.\n",
			result.FunctionalRoots,
		)
		// Ignored: the rest of the same message, and the same exit code says it either way.
		fmt.Fprintln(os.Stderr, "  A table built from a partial registry is silently missing families.")
		os.Exit(1)
	}

	// CollapseFamilies is shipped as a framework fact, so the claim is re-measured here rather than
	// at review time.
	//
	// The claim was once verified by generating against two consumer repositories and diffing to zero. Both import one
	// shared stylesheet, so they share its `@theme` and its `@utility` blocks: that diff measured a shared dependency,
	// and two repositories that cannot differ cannot detect a table that varies. Re-measured against
	// internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/testdata/independent_theme.css, which
	// shares nothing, the families did hold: the same 44 then, identical down to the value each was discovered at,
	// across a registry that differs by 25 functional roots and 7,850 probed pairs. The instrument that had been
	// asserting it was not measuring it.
	//
	// It is opt-in rather than required, which is where this differs from generate_descriptor_base.
	// That generator's entire job is to separate framework from repository, so one system leaves it
	// nothing to do and it refuses. This one's job is to print families, and the families are only
	// one of several tables it writes: the rest are per-repository by construction and a second
	// system cannot speak to them. Refusing one system here would make the ordinary regeneration
	// impossible in service of a check that covers a fraction of the output. So the flag is a gate
	// an upgrade runs, and the file records whether it was run.
	verifiedAgainst := make([]verifiedSystem, 0, len(invarianceInputs))
	for _, raw := range invarianceInputs {
		other := parseDesignSystemInput(raw)
		otherResult, enumerateError := enumerate(other.entryPoint, other.resolveRoot)
		if enumerateError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(
				os.Stderr,
				"generate_collapse: enumerating %s for the invariance check: %v\n",
				other.entryPoint,
				enumerateError,
			)
			os.Exit(1)
		}
		if otherResult.TailwindVersion != result.TailwindVersion {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(
				os.Stderr,
				"generate_collapse: %s is Tailwind %s and %s is Tailwind %s; refusing to compare Tailwind versions.\n",
				*entryPoint,
				result.TailwindVersion,
				other.entryPoint,
				otherResult.TailwindVersion,
			)
			os.Exit(1)
		}

		// A second system that produced the same registry is the same observation wearing two
		// names, which is the exact failure this check exists to have caught. Refused rather than
		// counted, because a zero from it looks identical to a real one.
		if otherResult.FunctionalRoots == result.FunctionalRoots && otherResult.PairsProbed == result.PairsProbed {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "generate_collapse: %s and %s produce the same registry (%d roots, %d pairs).\n",
				*entryPoint, other.entryPoint, result.FunctionalRoots, result.PairsProbed)
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintln(
				os.Stderr,
				"  Two design systems that cannot differ cannot cohere invariance; they are one observation under two names.",
			)
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintln(
				os.Stderr,
				"  Two repositories importing one shared stylesheet share its @theme, so they cannot tell a framework fact from theirs.",
			)
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintln(
				os.Stderr,
				"  Use a theme written in this repository: the independent one in tools/generate_descriptor_base/testdata or the public one in collapse/testdata.",
			)
			os.Exit(1)
		}

		if familySignature(otherResult.Families) != familySignature(result.Families) {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "generate_collapse: CollapseFamilies is NOT repository-invariant.\n")
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintf(os.Stderr, "  %s reports %d families; %s reports %d.\n",
				*entryPoint, len(result.Families), other.entryPoint, len(otherResult.Families))
			for _, line := range differingFamilies(result.Families, otherResult.Families) {
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintf(os.Stderr, "  %s\n", line)
			}
			// Ignored: the rest of the same message, and the same exit code says it either way.
			fmt.Fprintln(
				os.Stderr,
				"  The table cannot ship as a framework fact. This finding is worth more than the confirmation.",
			)
			os.Exit(1)
		}
		verifiedAgainst = append(verifiedAgainst, verifiedSystem{
			entryPoint: otherResult.EntryPoint,
			counts:     fmt.Sprintf("%d roots, %d pairs", otherResult.FunctionalRoots, otherResult.PairsProbed),
		})
	}
	result.VerifiedAgainst = verifiedAgainst

	rendered, renderError := render(result)
	if renderError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_collapse: %v\n", renderError)
		os.Exit(1)
	}

	orderRendered, renderOrderError := renderOrder(result)
	if renderOrderError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_collapse: %v\n", renderOrderError)
		os.Exit(1)
	}
	orderPath := filepath.Join(filepath.Dir(*output), "property_order_table.go")

	// Both generated files are checked, because this generator writes two and used to check one.
	//
	// The check branch returned before `renderOrder` was ever called, so `property_order_table.go`
	// was written by a normal run and compared by nothing. A stale property table then reported
	// "current" in the same breath as the collapse table it does check, which is worse than an
	// unchecked file: the run says a name that sounds like both.
	//
	// Found by a class the ordering table could not place at all. `--enter-opacity` is absent from
	// the 359 properties while `-check` reported current, and those two facts cannot both be true
	// of one measured object.
	if *check {
		type generatedFile struct {
			path     string
			rendered []byte
			stale    string
		}
		for _, file := range []generatedFile{
			{
				*output,
				rendered,
				"The installed Tailwind collapses a different set of families than the committed table records.",
			},
			{
				orderPath,
				orderRendered,
				"The installed Tailwind sorts by a different property order than the committed table records.",
			},
		} {
			committed, readError := os.ReadFile(file.path)
			if readError != nil {
				// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this
				// lands.
				fmt.Fprintf(os.Stderr, "generate_collapse: cannot read %s to check it: %v\n", file.path, readError)
				os.Exit(1)
			}
			if !bytes.Equal(committed, file.rendered) {
				// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this
				// lands.
				fmt.Fprintf(
					os.Stderr,
					"generate_collapse: %s is stale for Tailwind %s.\n",
					file.path,
					result.TailwindVersion,
				)
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintf(os.Stderr, "  %s\n", file.stale)
				// Ignored: the rest of the same message, and the same exit code says it either way.
				fmt.Fprintln(os.Stderr, "  Regenerate it and read the diff: what changed is what this upgrade changed.")
				os.Exit(1)
			}
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(
			os.Stderr,
			"generate_collapse: %s and %s are current for Tailwind %s (%d families, %d ordered properties).\n",
			*output,
			orderPath,
			result.TailwindVersion,
			len(result.Families),
			len(result.PropertyOrder),
		)
		return
	}
	if writeError := os.WriteFile(orderPath, orderRendered, 0o644); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_collapse: %v\n", writeError)
		os.Exit(1)
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"generate_collapse: wrote %s \u2014 %d ordered properties.\n",
		orderPath,
		len(result.PropertyOrder),
	)

	if writeError := os.WriteFile(*output, rendered, 0o644); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "generate_collapse: %v\n", writeError)
		os.Exit(1)
	}

	// A root no probe could reach is unmeasured rather than empty, and every table is missing it for
	// a reason nobody could infer from its absence. Four bugs in this generator were exactly that,
	// so the count is printed rather than left for someone to notice.
	if len(result.UnreachableRoots) > 0 {
		// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
		fmt.Fprintf(
			os.Stderr,
			"generate_collapse: %d roots were unreachable by every probe value and are absent from the tables:\n",
			len(result.UnreachableRoots),
		)
		for _, root := range result.UnreachableRoots {
			// Ignored: the rest of the same summary, which changes nothing already written.
			fmt.Fprintf(os.Stderr, "  %s\n", root)
		}
		// Ignored: the rest of the same summary, which changes nothing already written.
		fmt.Fprintln(
			os.Stderr,
			"  Each needs a probe value it accepts, or it is silently missing rather than known to have nothing.",
		)
	}

	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(os.Stderr, "generate_collapse: wrote %s \u2014 Tailwind %s, %d families from %d pairs over %d roots.\n",
		*output, result.TailwindVersion, len(result.Families), result.PairsProbed, result.FunctionalRoots)
}

// enumerate runs the Node script that asks the real Tailwind.
//
// Node's stderr is passed through rather than captured, so a resolution failure inside the script
// reaches the operator instead of being swallowed into a parse error about empty input.
func enumerate(entryPoint string, resolveRoot string) (*enumeration, error) {
	absoluteEntryPoint, absolutePathError := filepath.Abs(entryPoint)
	if absolutePathError != nil {
		return nil, fmt.Errorf("resolving %s: %w", entryPoint, absolutePathError)
	}
	if _, statError := os.Stat(absoluteEntryPoint); statError != nil {
		return nil, fmt.Errorf("entry point %s is not readable: %w", absoluteEntryPoint, statError)
	}

	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	scriptPath := filepath.Join(directory, "enumerate.mjs")

	// The resolve root defaults to the entry point's directory, which is what every repository
	// invocation gets and what the script did unconditionally before. It is named explicitly only
	// for a design system that lives outside the tree holding the `node_modules` it needs, which is
	// the checked-in independent theme and nothing else so far.
	arguments := []string{scriptPath, absoluteEntryPoint}
	if resolveRoot != "" {
		absoluteResolveRoot, absolutePathError := filepath.Abs(resolveRoot)
		if absolutePathError != nil {
			return nil, fmt.Errorf("resolving %s: %w", resolveRoot, absolutePathError)
		}
		if _, statError := os.Stat(filepath.Join(absoluteResolveRoot, "node_modules")); statError != nil {
			return nil, fmt.Errorf(
				"resolve root %s has no node_modules, so `tailwindcss` cannot resolve from it: %w",
				absoluteResolveRoot,
				statError,
			)
		}
		arguments = append(arguments, absoluteResolveRoot)
	}

	command := exec.Command("node", arguments...)
	command.Stderr = os.Stderr

	stdout, outputError := command.Output()
	if outputError != nil {
		return nil, fmt.Errorf("running the enumeration: %w", outputError)
	}

	var result enumeration
	if decodeError := json.Unmarshal(stdout, &result); decodeError != nil {
		return nil, fmt.Errorf("parsing the enumeration: %w", decodeError)
	}
	return &result, nil
}

// render writes the Go source for the table.
//
// Gofmt is applied here rather than left to the caller so that `-check` compares bytes that a
// formatter cannot later change, which is what makes the check a real gate rather than a source of
// spurious failures.
func render(result *enumeration) ([]byte, error) {
	var buffer bytes.Buffer

	fmt.Fprintf(
		&buffer,
		`// Code generated by internal/typescript_language/rules/tailwind/tools/generate_collapse. DO NOT EDIT.
//
// Regenerate with:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_collapse -entry-point <theme.css>
//
// Source: Tailwind %s, enumerated from
// %s.
// %d functional roots, the framework's pairs among them %d, of which %d collapse.
//
// Each entry is a fact about roots rather than about classes: %s
// holds for every value the two roots share, so the table is small and does not grow with the
// codebase. Enumerated from the design system's own class list rather than from any codebase's
// usage, because a table built from observed classes is silently missing every family nobody has
// written yet.
//
// Only CollapseFamilies is claimed invariant, and it is enumerated over the framework's own roots so
// that it can be. The entry point and the registry size above are this design system's. Whether a
// family's pair is a finding on a given theme is not in the table: an absorption is reported only
// where the theme spells the survivor apart from both inputs, and enforce-canonical-classes asks the
// run's signatures that.
%s
package tailwind

// CollapseFamily is two utility roots that merge into one: a third, `+"`px + py => p`"+`, or one of the
// two, `+"`px + pl => px`"+`, an absorption, where the survivor already sets everything the other does.
//
// The merge only happens when everything except the root already agrees between the two classes:
// their variants, their importance, and their value. That precondition is the gate's job; this
// table answers only "if those match, do these two roots have a shorthand".
type CollapseFamily struct {
	First  string
	Second string
	Output string
	// RequiresLogicalToPhysical is true when the canonicalizer collapses this pair only while it
	// reads logical properties as their physical longhands, its logicalToPhysical option. With
	// `+"`logical: false`"+`, enforce-canonical-classes skips the family.
	RequiresLogicalToPhysical bool
}

// CollapseFamilies is every family the installed Tailwind knows, sorted by input roots.
//
// Upstream ships shorthand data and it does not derive this. Two maps keyed on CSS property,
// `+"`padding-inline: [padding-left, padding-right]`"+` and its kin, cover inset, margin, padding,
// scroll-margin, scroll-padding, border width/style/colour, gap, overflow, overscroll-behavior and
// ten logical block/inline pairs. This is keyed on utility roots, `+"`pl + pr => px`"+`, and bridging the
// two key spaces is `+"`canonicalizeCandidates`, the signature-equivalence search `enumerate.mjs`"+`
// prices at eight to ten thousand lines that changes every Tailwind minor.
//
// It also holds families no CSS shorthand covers, which is the half that makes the two genuinely
// different questions rather than one restated: `+"`h + w => size`, `skew`, `translate`, the `rounded-*`"+`
// corners, the `+"`mask-*` edges and `border-spacing`"+` collapse through a utility relationship rather
// than a property one.
var CollapseFamilies = []CollapseFamily{
`,
		result.TailwindVersion,
		result.EntryPoint,
		result.FunctionalRoots,
		result.PairsProbed,
		len(result.Families),
		exampleFamily(result.Families),
		invarianceProvenance(result.VerifiedAgainst),
	)

	for _, entry := range result.Families {
		if len(entry.Inputs) != 2 {
			return nil, fmt.Errorf("family %v does not have exactly two inputs", entry.Inputs)
		}
		fields := []string{
			fmt.Sprintf("First: %q", entry.Inputs[0]),
			fmt.Sprintf("Second: %q", entry.Inputs[1]),
			fmt.Sprintf("Output: %q", entry.Output),
			fmt.Sprintf("RequiresLogicalToPhysical: %t", entry.RequiresLogicalToPhysical),
		}
		oneLine := "{" + strings.Join(fields, ", ") + "},"
		// The tab and the family. One whose line would pass the house's limit, an absorption of two long roots
		// such as `-backdrop-hue-rotate`, is written a field to a line, which gofmt keeps and aligns.
		if consistency_no_long_line.TabColumns+utf8.RuneCountInString(oneLine) <= consistency_no_long_line.Limit {
			fmt.Fprintf(&buffer, "\t%s\n", oneLine)
			continue
		}
		buffer.WriteString("\t{\n")
		for _, field := range fields {
			fmt.Fprintf(&buffer, "\t\t%s,\n", field)
		}
		buffer.WriteString("\t},\n")
	}

	fmt.Fprintf(&buffer, `}

// RootSelectorShapes used to be printed here and is not any more.
//
// internal/tailwind's SelectorShapeForRoot reads the nested-rule wrapper off the ported handle
// bodies, which is where upstream keeps it. The eight shapes this printed are reproduced exactly,
// and a repository block that declares a nested selector is answered rather than missed.

// ColorNames used to be printed here and is not any more.
//
// internal/rules/tailwind's valueIsColorIn asks the live theme's `+"`--color`"+` namespace, which is what
// upstream does, with IsColorKeyword beside it for the three keywords that sit in no namespace.
// Measured before the deletion: 558 of its 561 names answered by the theme and the other 3 by
// colorKeywords, 0 uncovered, and the table knew nothing of the colours any other repository
// declares, because it was generated from one.

// TailwindVersion is the version these families were enumerated from.
//
// Recorded so a mismatch between this and the installed Tailwind is greppable, and so a reader of a
// finding can tell which side's opinion produced it.
const TailwindVersion = %q
`, result.TailwindVersion)

	formatted, sourceError := format.Source(buffer.Bytes())
	if sourceError != nil {
		return nil, fmt.Errorf("formatting the generated table: %w", sourceError)
	}
	return formatted, nil
}

// renderOrder writes the class-ordering data to its own file.
//
// Separate from the main table only because it is generated from a different question. It is small:
// Tailwind's sort is a comparator over a property-order list, not a position per class, so this is
// a few hundred rows rather than the 37,643 a per-class table would need.
func renderOrder(result *enumeration) ([]byte, error) {
	var buffer bytes.Buffer

	fmt.Fprintf(
		&buffer,
		`// Code generated by internal/typescript_language/rules/tailwind/tools/generate_collapse. DO NOT EDIT.
//
// Regenerate with:
//
//	go run ./internal/typescript_language/rules/tailwind/tools/generate_collapse -entry-point <theme.css>
//
// Source: Tailwind %s. %d ordered properties.
//
// Tailwind sorts utilities into a stable total order, and enforce-consistent-class-order reports
// class lists written in a different one. Its own sort is about twenty-five lines: compare by
// variant, then by the first differing index into an ordered list of CSS property names, then by
// declaration count descending, then alphabetically.
//
// Porting that comparator needs this list rather than a position per class. A per-class table was
// built first and measured at 37,643 entries and 2.0 MB; this is the same answer in a few hundred
// rows, verified exact against Tailwind over 2,465 real class literals and 296 shuffled ones.

package tailwind

// PropertyOrder is the position of each CSS property in Tailwind's sort order.
//
// Custom properties belong here too. --tw-ring-color has a position, and excluding dash-prefixed
// names left ring-(--color) with an empty sort key, falling through to the alphabetical tiebreak.
var PropertyOrder = map[string]int{
`,
		result.TailwindVersion,
		len(result.PropertyOrder),
	)

	for position, property := range result.PropertyOrder {
		fmt.Fprintf(&buffer, "\t%q: %d,\n", property, position)
	}

	fmt.Fprintf(&buffer, `}

// SortOverrideProperties used to be printed here and is not any more.
//
// It held the twelve values a `+"`--tw-sort`"+` declaration can carry, and nothing read it. The latch it
// describes is real and is implemented in walk.go: `+"`PropertySort` reads a `--tw-sort`"+` declaration's
// value and looks it up in `+"`PropertyOrder`"+`, so a value that names a known property latches the order
// there and a value that does not falls through. Neither branch consults a list of which values are
// legal, because the lookup answers that by hitting or missing.

`)

	// The three ordering tables used to be printed between here and VariantOrder.
	//
	// OrderingPropertiesByRoot, OrderingPropertiesByStatic and OrderingPropertiesByClass held 312,
	// 893 and 65 entries and nothing read any of them. The class-order comparator moved onto the live
	// design system in cccaed1 and left them behind, and printing a table nobody reads is how 1,270
	// dead entries survive a passing build.
	//
	// If a consumer needs a root's emitted declarations again, ask an emitter in
	// internal/typescript_language/rules/tailwind/collapse/frameworkhandlers.go rather than reviving these: an emitter
	// branches on the resolved value, which a table keyed on a root cannot.
	fmt.Fprintf(&buffer, `// VariantOrder is the position of each variant prefix in Tailwind's sort order.
//
// Asked of Tailwind rather than guessed. Ranking variants by prefix length put focus: before
// hover: because it is shorter, which is not the order Tailwind emits them in.
var VariantOrder = map[string]int{
`)
	for position, variant := range result.VariantOrder {
		fmt.Fprintf(&buffer, "\t%q: %d,\n", variant, position)
	}

	fmt.Fprintln(&buffer, "}")

	return format.Source(buffer.Bytes())
}

// exampleFamily names a real entry in the doc comment, so the file explains itself with something
// from this Tailwind rather than with a hardcoded example that may no longer be true.
func exampleFamily(families []family) string {
	for _, entry := range families {
		if len(entry.Inputs) == 2 && entry.Inputs[0] == "px" && entry.Inputs[1] == "py" {
			return "`px + py => p`"
		}
	}
	if len(families) > 0 && len(families[0].Inputs) == 2 {
		return "`" + strings.Join(families[0].Inputs, " + ") + " => " + families[0].Output + "`"
	}
	return "a family"
}
