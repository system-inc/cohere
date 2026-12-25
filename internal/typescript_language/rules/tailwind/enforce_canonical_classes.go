package tailwind

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	esregexp "github.com/system-inc/cohere/internal/typescript_language/ecmascript/regexp"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

func messageCanonicalCollapse(inputs []string, output string) rule.Message {
	return rule.Message{
		Id: "canonicalCollapse",
		Description: "The classes \"" + strings.Join(inputs, "\", \"") + "\" say the same thing as \"" +
			output + "\". Class names are the one part of this codebase with no compiler, so the only " +
			"way anyone finds them is by reading and searching text, and two files that mean the same " +
			"layout should say it the same way. Otherwise a search for one spelling misses the other " +
			"and the design system's vocabulary quietly forks.",
	}
}

// messageCanonicalSingle is upstream's own `single` message, word for word, because better-tailwindcss
// prints it and a project running both linters should read one finding the same way in each (#15swfzq).
func messageCanonicalSingle(className string, canonical string) rule.Message {
	return rule.Message{
		Id:          "canonicalSingle",
		Description: "The class: \"" + className + "\" can be simplified to \"" + canonical + "\".",
	}
}

// EnforceCanonicalClassesOptions lets a project name the surfaces that carry class strings, and
// exempt classes it does not want rewritten.
type EnforceCanonicalClassesOptions struct {
	TailwindLocationOptions
	TailwindClassLiteralOptions
	// Ignore lists regular expressions for classes to leave alone, matching the option upstream
	// takes. The oxlint configuration supplies one, and a rule that declared no options at all made
	// oxlint refuse the whole plugin with "does not accept options", which failed as a silent
	// zero-finding run rather than a crash.
	Ignore []string `json:"ignore"`
	// Collapse is upstream's `collapse`, on by default: whether classes that merge into one are
	// reported. Off, upstream still reports a single class Tailwind rewrites, and so does this rule.
	Collapse *bool `json:"collapse"`
	// Logical is upstream's `logical`, on by default: whether the canonicalizer reads logical
	// properties as their physical longhands when it compares classes. Off, the families that only
	// merge through that reading are not reported. Which families those are is measured by the
	// generator, per family, as RequiresLogicalToPhysical.
	Logical *bool `json:"logical"`
}

// EnforceCanonicalClasses reports class sets that collapse into a shorter, equivalent set.
//
//	valid:   <div className="px-4 py-2" />
//	valid:   <div className="w-8 h-4" />
//	valid:   <div className="px-4 sm:py-4" />
//	invalid: <div className="px-4 py-4" />
//	invalid: <div className="w-8 h-8" />
//	invalid: <div className="mt-1 mb-1 ml-1 mr-1" />
//
// This is the rule the collapse table exists for, and the one that cost the most to make portable.
// Tailwind's own answer comes from `canonicalizeCandidates`, a signature-equivalence search over the
// entire utility registry: it compiles each candidate to CSS, builds a property-to-value signature,
// enumerates every other root, reprints under each, intersects, then enumerates subsets. Porting
// that search was rejected twice, at eight to ten thousand lines that change every Tailwind minor.
//
// Porting its answers is a different proposition. The framework's 315 functional roots pair 49,455
// ways, of which 243 collapse, and each family is a fact about roots rather than a computation per
// class: `px + py => p` holds for every value the two roots share. So this rule reads a generated table
// and needs no JavaScript runtime at lint time. 199 of the families are absorptions, `px + pl => px`,
// and whether one is a finding is the theme's: only where the survivor is spelled apart from both
// inputs, which the rule asks of the run's signatures.
//
// # What it can and cannot see
//
// Measured by diffing this rule against the real Tailwind over a large project's literals with planted
// violations: 13 of Tailwind's 14 findings, and zero false positives.
//
// The one miss is `text-sm + leading-relaxed => text-sm/relaxed`, which merges by folding one
// class's value into the other's slash modifier rather than producing a third root. That is a
// different mechanism from a root family and no root table can express it.
//
// The error direction is deliberate and is the important part. This rule under-reports rather than
// over-reports, so its failure is a finding that does not appear, which someone notices, rather than
// noise on correct code, which is how a rule gets turned off.
//
// # One class at a time
//
// A class Tailwind rewrites on its own is reported too, in upstream's words and with its fix: `start-4`
// is `inset-s-4`, `[&>*]:` is `*:`, `bg-[var(--a)]` is `bg-(--a)`. That is a separate question from the
// pairs, answered by the Canonicalizer, a pass-by-pass port of `canonicalizeCandidates` for a single
// class (#15swfzq), and kept out of the collapse table on purpose: a generator that counted one-class
// rewrites as families reported 1,326 families including `-bg-conic + -end => -inset-e`, where one
// class rewrote alone and the other was an unrelated neighbour.
//
// What it cannot see yet is named rather than implied. Of upstream's ten utility passes, the
// Canonicalizer runs bgGradientToLinear and deprecatedUtilities; of its four variant passes,
// modernizeArbitraryValuesVariant.
// A class only an unported pass rewrites, such as `z-[1]` (arbitraryUtilities) or `flex-grow`
// (bareValueUtilities), is not reported, and canonical_unported_public.json lists every such class on the
// public theme by pass. The direction is the one this rule holds everywhere: a missing pass is
// a finding that does not appear.
//
// # Why the preconditions are the whole rule
//
// Two classes only merge when everything except their root already agrees: their variants, their
// importance, and their value. `px-4 py-4` becomes `p-4`, but `px-4 py-2` collapses to nothing and
// so does `px-4 sm:py-4`. Getting that wrong in the permissive direction reports correct code. A value
// agrees when the two spell it alike, or, as upstream decides it, when the pair and the shorthand compile
// alike: `w-rail h-14` is `size-14` on a theme whose rail is 3.5rem, and the shorthand is spelled as the
// listed class upstream takes first, `size-14` for `w-rail h-rail` too (#sbb2hke).
//
// No fix, deliberately. The collapse is mechanical but the rewrite is not: the replacement has to
// be spliced into a class list whose order is `enforce-consistent-class-order`'s concern, and a
// rewrite that also reordered would fight it. Reporting the shorter spelling is enough for an
// author to act on.
var EnforceCanonicalClasses = rule.Rule[EnforceCanonicalClassesOptions]{
	Name: "better-tailwindcss/enforce-canonical-classes",
	// The checker reads the themes the settings name, their declared types and their strings' contextual
	// types, both from declarations and never from a body (ThemeSelector).
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	// The design system: its stylesheets, read through the recording file system (DesignSystemFileSystem).
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem,
	Run: func(ruleContext rule.Context, options rule.Given[EnforceCanonicalClassesOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// Read before the design system is resolved: reading is pure, and a run that declines for want
		// of a Tailwind entry point must still reach it, or the registry's decoder agreement check
		// never looks at this rule (#zwd43jn).
		configured, isConfigured := options.Read()

		// Resolved once per file and before the listeners are built, matching the other two migrated
		// rules. A project with no Tailwind is silence with nothing wrong; a project whose CSS will
		// not parse is reported once per file rather than swallowed.
		designSystem := DesignSystemForProgramAt(ruleContext.Program, configured.Location())
		if designSystem.Error != nil {
			if ruleContext.Program == nil {
				return nil
			}
			// No Tailwind entry point is silence with nothing wrong in a project without Tailwind, and
			// a skip --coverage names, so a project that enables this rule without one can see it (#pa7k7zv).
			if skipWithoutTailwind(ruleContext, designSystem.Error) {
				return nil
			}
			return declineListeners(ruleContext, "enforce-canonical-classes", designSystem)
		}

		surfaces := DefaultClassLiteralSurfaces()
		var ignore []string
		collapse := canonicalCollapseOptions{enabled: true, logical: true}
		if isConfigured {
			if configured.Collapse != nil {
				collapse.enabled = *configured.Collapse
			}
			if configured.Logical != nil {
				collapse.logical = *configured.Logical
			}
			surfaces = configured.ClassLiteralSurfaces()
			ignore = configured.Ignore
		}

		reader := surfaces.ReaderFor(ruleContext.FileCache, ruleContext.TypeChecker)
		ignored := compileIgnorePatterns(ignore)
		// Every result that built carries its Canonicalizer, from loadedDesignSystemResult. One without it
		// was put together by hand, and building one here would build a fresh memo for every file, the
		// second build path design_system.go exists to refuse, so the rule declines as it does with no
		// System.
		if designSystem.Canonicalizer == nil {
			return nil
		}

		// Upstream signs every class under the same options it collapses with, so a project that turns
		// collapse off compares signatures without expanding shorthands.
		canonicalizer := designSystem.Canonicalizer.WithFeatures(
			tailwindcollapse.SignatureFeaturesFor(collapse.enabled, collapse.logical),
		)

		report := func(node *ast.Node) {
			for _, literal := range reader.ClassLiteralsIn(node) {
				var merged map[string]bool
				if collapse.enabled {
					merged = reportCollapses(ruleContext, literal, ignored, designSystem, canonicalizer, collapse)
				}
				reportSingles(ruleContext, literal, ignored, designSystem.System, canonicalizer, merged)
			}
			for _, segments := range reader.ClassTemplateSegmentsIn(node) {
				reportTemplateCanonical(ruleContext, segments, ignored, designSystem, canonicalizer, collapse)
			}
		}

		listeners := rule.Listeners{}
		for _, kind := range ListenerKinds() {
			listeners[kind] = report
		}
		return listeners
	},
}

// reportCollapses finds mergeable sets in one literal and reports the shorter spelling, returning the
// classes it reported as merged so reportSingles leaves them to this finding.
//
// Applied repeatedly, because collapses compose: `mt-1 mb-1 ml-1 mr-1` becomes `m-1` only through
// `mt+mb => my`, then `ml+mr => mx`, then `my+mx => m`. Tailwind's result for the four is the same
// `m-1`, which upstream names once and this names at each step on the way to it.
//
// A collapse's finding sits on the first written class it stands for. Upstream 4.11.0 reports one
// finding per class taking part, each at its own range, the first carrying the fix: `w-4 h-4` reports
// at `w-4` and at `h-4`. This reports one, where upstream's first sits, and the count is #spttmkt's. A
// literal whose source is not its decoded value has no class ranges to give, and its findings sit on
// the literal (literalClassTokens).
func reportCollapses(
	ruleContext rule.Context,
	literal ClassLiteral,
	ignored []*ignorePattern,
	designSystem DesignSystemResult,
	canonicalizer *tailwindcollapse.Canonicalizer,
	collapse canonicalCollapseOptions,
) map[string]bool {
	classes := SplitClasses(literal.Text)
	collapses, reported := collapsesIn(
		classes,
		ignored,
		ruleContext.PatternTimedOut,
		designSystem,
		canonicalizer,
		collapse,
	)
	if len(collapses) == 0 {
		return reported
	}
	// The rule declines a file with no source before it listens, so the source is always here.
	classTokens, _ := literalClassTokens(ruleContext.SourceFile.Text(), literal, classes)
	for _, found := range collapses {
		ruleContext.ReportRange(
			classFindingRange(literal, classTokens, firstClassIndexOf(classes, found.written)),
			messageCanonicalCollapse(found.inputs, found.output),
		)
	}
	return reported
}

// canonicalCollapse is one mergeable set and the class it becomes.
type canonicalCollapse struct {
	inputs []string
	output string
	// written is the classes as written that the set stands for: the inputs themselves at the first
	// step, and the classes behind an earlier step's output after it.
	written []string
}

// collapsesIn finds every collapse among a list of classes, returning the classes that took part so
// the singles pass leaves them to the collapse's finding.
//
// Applied repeatedly, because collapses compose: `mt-1 mb-1 ml-1 mr-1` becomes `m-1` only through
// `mt+mb => my`, then `ml+mr => mx`, then `my+mx => m`, and each step is reported.
//
// A finding is reported only when what it made survives as a class the author did not write, which is
// upstream's test carried through the chain: better-tailwindcss reports a collapse when Tailwind's result
// for the whole list holds a class the list does not (#w6pn9wv). So `p-4 pt-4 pb-4` is silent though
// `pt-4 pb-4` is `py-4`, since `p-4` absorbs that `py-4` and the list ends as the `p-4` it began with. An
// absorption spelled as one of its inputs drops the other class and reports nothing, and a class that
// drops out of the list without a reported finding is silent too, as upstream gives it no entry.
//
// Upstream runs each class through its single-class passes before it collapses any, and this merges the
// classes as written. Measured on #sbb2hke's grid, the two orders reach the same collapse here, because
// a pair whose values are spelled apart is compared by signature in mergeOnce and its shorthand spelled
// by CollapseSpelling: `w-[1rem] h-[1rem]` is `size-4` either way. The one pair that differed,
// `-ml-[3px] -mr-[3px]`, is one where upstream's own answer depends on what it was asked before.
func collapsesIn(
	classes []string,
	ignored []*ignorePattern,
	overrun esregexp.Overrun,
	designSystem DesignSystemResult,
	canonicalizer *tailwindcollapse.Canonicalizer,
	collapse canonicalCollapseOptions,
) ([]canonicalCollapse, map[string]bool) {
	if len(classes) < 2 {
		return nil, nil
	}

	// One class still in the list, with the findings that made it and the written classes it stands for.
	// A class the author wrote carries no finding and stands for itself.
	type listedClass struct {
		className string
		findings  []int
		standsFor []string
	}
	written := make(map[string]bool, len(classes))
	remaining := make([]listedClass, 0, len(classes))
	for _, className := range classes {
		if written[className] || isIgnored(className, ignored, overrun) {
			continue
		}
		written[className] = true
		remaining = append(remaining, listedClass{className: className, standsFor: []string{className}})
	}

	var found []canonicalCollapse
	// Every merge leaves the list a class shorter, so the passes end within its length; the bound is the
	// list rather than a count of chain steps, since a silent absorption takes a pass too.
	for passes := len(remaining); passes > 0; passes-- {
		names := make([]string, len(remaining))
		for index, entry := range remaining {
			names[index] = entry.className
		}
		merge, didMerge := mergeOnce(names, designSystem, canonicalizer, collapse)
		if !didMerge {
			// Nearly every list, which merges nothing at all and is left whole.
			if len(found) == 0 && len(remaining) == len(written) {
				return nil, nil
			}
			break
		}

		next := make([]listedClass, 0, len(remaining))
		var survivor *listedClass
		var consumed []int
		// The written classes behind both inputs, so a later step that merges `my-1` and `mx-1` still
		// knows it covers `mt-1 mb-1 ml-1 mr-1`. An absorbed class's are left out of the survivor's: upstream
		// counts a class its result never needed as no part of the finding, so `pl-rail px-rail py-rail`'s
		// one `p-14` sits on `px-rail` and not on the `pl-rail` written before it.
		var standsFor []string
		for index := range remaining {
			entry := remaining[index]
			switch {
			case merge.absorbed && entry.className == merge.output:
				survivor = &listedClass{
					className: entry.className,
					findings:  entry.findings,
					standsFor: entry.standsFor,
				}
			case entry.className == merge.inputs[0] || entry.className == merge.inputs[1]:
				consumed = append(consumed, entry.findings...)
				standsFor = append(standsFor, entry.standsFor...)
			default:
				next = append(next, entry)
			}
		}
		if !merge.absorbed {
			// The output already in the list is a class the author wrote or one already made, and either way
			// it is not new: written, upstream's result holds nothing the list did not, and the steps that
			// made it here are not reported.
			survivor = &listedClass{
				className: merge.output,
				findings:  append(consumed, len(found)),
				standsFor: standsFor,
			}
			// A copy, since the survivor's list grows if a later step's output repeats it.
			found = append(found, canonicalCollapse{
				inputs:  merge.inputs,
				output:  merge.output,
				written: append([]string(nil), standsFor...),
			})
			for index := range next {
				if next[index].className != merge.output {
					continue
				}
				if !written[merge.output] {
					next[index].findings = append(next[index].findings, survivor.findings...)
					next[index].standsFor = append(next[index].standsFor, survivor.standsFor...)
				}
				survivor = nil
				break
			}
		}
		if survivor != nil {
			next = append(next, *survivor)
		}
		remaining = next
	}

	// Reported are the findings whose classes survive, and silent are the classes the author wrote that
	// are gone from the list, whether a reported finding took them or an absorption dropped them.
	reportedFindings := map[int]bool{}
	surviving := map[string]bool{}
	for _, entry := range remaining {
		surviving[entry.className] = true
		for _, index := range entry.findings {
			reportedFindings[index] = true
		}
	}
	var collapses []canonicalCollapse
	for index, candidate := range found {
		if reportedFindings[index] {
			collapses = append(collapses, candidate)
		}
	}
	silent := map[string]bool{}
	for className := range written {
		if !surviving[className] {
			silent[className] = true
		}
	}
	return collapses, silent
}

// reportTemplateCanonical judges the static runs of a template with holes, each run on its own.
//
// Upstream 4.9.1 reads each piece of a template as a literal, so a collapse pairs classes within one
// piece and never across a hole: measured under ESLint with a real project's theme, `px-4 py-4 ${x}` and
// `w-8 h-8 ${x}` report, `px-4 ${x} py-4` is silent. A class glued to a hole is judged as written,
// so `z-[1]${x}` reports and `px-4 py-4${x}` collapses.
//
// A collapse is reported at its run, as a literal's is at the literal, and offers no fix, as a
// literal's does not. A single is reported at its own class, and fixed only where the class has its
// own source range, no hole touches it and it is not a repeat in its run. Upstream rewrites
// `z-[1]${x}` to `z-1${x}`, which is right for that class and wrong for `z-[1]${x}` where the hole
// holds `0`: the rename turns the half the author wrote into a different half. A repeat is
// no-duplicate-classes's to delete, as in reportSingles.
func reportTemplateCanonical(
	ruleContext rule.Context,
	segments []ClassSegment,
	ignored []*ignorePattern,
	designSystem DesignSystemResult,
	canonicalizer *tailwindcollapse.Canonicalizer,
	collapse canonicalCollapseOptions,
) {
	system := designSystem.System
	if system == nil {
		return
	}
	// The rule declines a file with no source before it listens, so the source is always here.
	for _, run := range TemplateRunsOf(ruleContext.SourceFile.Text(), segments) {
		var merged map[string]bool
		if collapse.enabled {
			var collapses []canonicalCollapse
			collapses, merged = collapsesIn(
				run.Texts(), ignored, ruleContext.PatternTimedOut, designSystem, canonicalizer, collapse)
			for _, found := range collapses {
				ruleContext.ReportRange(run.Range, messageCanonicalCollapse(found.inputs, found.output))
			}
		}

		seenInRun := map[string]bool{}
		for _, class := range run.Classes {
			glued := class.GluedLeading || class.GluedTrailing
			repeated := !glued && seenInRun[class.Text]
			if !glued {
				seenInRun[class.Text] = true
			}
			if merged[class.Text] || isIgnored(class.Text, ignored, ruleContext.PatternTimedOut) ||
				!classExistsIn(class.Text, system) {
				continue
			}
			canonical := canonicalizer.CanonicalizeClass(class.Text)
			if canonical == class.Text {
				continue
			}

			var fixes []rule.Fix
			if class.Anchored && !glued && !repeated {
				fixes = []rule.Fix{rule.ReplaceRange(class.Range, canonical)}
			}
			ruleContext.Report(rule.Diagnostic{
				Range:      class.Range,
				Message:    messageCanonicalSingle(class.Text, canonical),
				SourceFile: ruleContext.SourceFile,
				Fixes:      fixes,
			})
		}
	}
}

// reportSingles reports each class Tailwind rewrites on its own, at that class, with a fix that rewrites
// the class's own text and nothing else.
//
// The finding sits on the class, where upstream 4.11.0 puts it: `"block z-[1] notaclass"` reports
// `z-[1]` at its own columns. A literal whose source is not its decoded value has no class ranges to
// give, and its findings sit on the literal (literalClassTokens).
//
// Filtered as upstream filters before asking: an ignored class is not asked about, and neither is one the
// design system cannot compile, which better-tailwindcss drops because Tailwind's canonicalizer crashes on
// some of them. A class already reported as part of a collapse is left to that finding, since upstream
// reports such a class once, under its `multiple` message, and one a collapse dropped without a finding,
// `pl-[1rem]` beside `px-4`, is not reported, since upstream gives it no entry.
//
// Every occurrence is reported, as upstream reports each one, and only the first gets the fix, for the
// reason reportDeprecations gives: `no-duplicate-classes` deletes a repeat, and renaming the same bytes
// would be refused as an overlap.
func reportSingles(
	ruleContext rule.Context,
	literal ClassLiteral,
	ignored []*ignorePattern,
	system *tailwindcollapse.LoadedDesignSystem,
	canonicalizer *tailwindcollapse.Canonicalizer,
	merged map[string]bool,
) {
	classes := SplitClasses(literal.Text)
	if len(classes) == 0 || system == nil {
		return
	}

	// The rule declines a file with no source before it listens, so the source is always here.
	classTokens, tokenized := literalClassTokens(ruleContext.SourceFile.Text(), literal, classes)
	// A literal holding a template hole is only partly known, so its classes are reported and its text is
	// never rewritten from the fragments the reader saw.
	canFix := tokenized && !strings.Contains(literal.Text, "${")

	for index, className := range classes {
		if merged[className] || isIgnored(className, ignored, ruleContext.PatternTimedOut) ||
			!classExistsIn(className, system) {
			continue
		}
		canonical := canonicalizer.CanonicalizeClass(className)
		if canonical == className {
			continue
		}

		var fixes []rule.Fix
		if canFix && !containsString(classes[:index], className) {
			fixes = []rule.Fix{rule.ReplaceRange(classTokens[index].Range, canonical)}
		}
		ruleContext.Report(rule.Diagnostic{
			Range:      classFindingRange(literal, classTokens, index),
			Message:    messageCanonicalSingle(className, canonical),
			SourceFile: ruleContext.SourceFile,
			Fixes:      fixes,
		})
	}
}

// canonicalCollapseOptions is what a collapse is allowed to use, from the rule's options.
type canonicalCollapseOptions struct {
	// enabled is upstream's `collapse`. Off, only single classes are reported.
	enabled bool
	// logical is upstream's `logical`: whether a family that merges only through the canonicalizer's
	// logical-to-physical reading counts.
	logical bool
}

// canonicalMerge is one pair mergeOnce merged and what became of it.
type canonicalMerge struct {
	inputs []string
	// output is the class the pair becomes, spelled as upstream spells it, or with absorbed the input that
	// survives.
	output string
	// absorbed is a merge that is no finding: one class drops into the other, which is the pair's spelling
	// or becomes it on its own, so the singles pass is the one to say so if anything does.
	absorbed bool
}

// mergeOnce finds the first mergeable pair and returns what it becomes, spelled as upstream spells it.
//
// The family table names the shorthand root, and the root swapped in prints the class upstream's
// collapse would reach by swapping roots, `size-rail` for `w-rail h-rail`. Upstream takes a listed class
// that signs alike before that one, `size-14`, so the swap is handed to CollapseSpelling, which keeps it
// only when no listed class signs alike or it cannot tell which one upstream takes.
//
// Families into a third root are tried before absorptions, so `px-rail pl-rail py-rail` merges `px-rail
// py-rail` into `p-14` and `p-14` then absorbs `pl-rail`, the one finding upstream reports, rather than
// first reporting `px-rail pl-rail` as `px-14`.
func mergeOnce(
	classes []string,
	designSystem DesignSystemResult,
	canonicalizer *tailwindcollapse.Canonicalizer,
	collapse canonicalCollapseOptions,
) (canonicalMerge, bool) {
	parsed := make([]candidateParts, 0, len(classes))
	groupKeys := make([]string, 0, len(classes))
	for _, className := range classes {
		parts, canParse := splitCandidateIn(className, designSystem.System)
		if !canParse {
			continue
		}
		parsed = append(parsed, parts)
		groupKeys = append(groupKeys, parts.groupKey())
	}

	// A class the design system does not know is not asked about, as upstream leaves it out of what it
	// canonicalizes: `rounded-tl-chip rounded-tr-chip` is no collapse on a theme with no chip. Asked only of
	// a pair the family table has already matched, and once per class: asked of every class before the
	// lookup, it cost the rule about 7% of its time on a consumer tree, for classes that pair with
	// nothing.
	known := make(map[int]bool, 2)
	exists := func(index int) bool {
		answer, asked := known[index]
		if !asked {
			answer = classExistsIn(parsed[index].ClassName, designSystem.System)
			known[index] = answer
		}
		return answer
	}

	// The absorptions met on the way, tried in the order they were met once no family into a third root
	// merges, so the pairs are walked once.
	type absorption struct {
		left, right int
		outputRoot  string
	}
	var absorptions []absorption
	for leftIndex := 0; leftIndex < len(parsed); leftIndex++ {
		for rightIndex := leftIndex + 1; rightIndex < len(parsed); rightIndex++ {
			// Variants and importance must already agree, since upstream collapses only within a group
			// sharing both. Relaxing it reports `px-4 sm:py-4`, which is correct code.
			if groupKeys[leftIndex] != groupKeys[rightIndex] {
				continue
			}
			left, right := parsed[leftIndex], parsed[rightIndex]

			outputRoot, hasFamily := collapseOutputFor(left.Root, right.Root, collapse)
			if !hasFamily {
				continue
			}
			if outputRoot == left.Root || outputRoot == right.Root {
				absorptions = append(
					absorptions,
					absorption{left: leftIndex, right: rightIndex, outputRoot: outputRoot},
				)
				continue
			}
			if !exists(leftIndex) || !exists(rightIndex) {
				continue
			}
			if merge, merges := mergePair(left, right, outputRoot, canonicalizer); merges {
				return merge, true
			}
		}
	}
	for _, candidate := range absorptions {
		if !exists(candidate.left) || !exists(candidate.right) {
			continue
		}
		merge, merges := mergePair(parsed[candidate.left], parsed[candidate.right], candidate.outputRoot, canonicalizer)
		if merges {
			return merge, true
		}
	}

	return canonicalMerge{}, false
}

// mergePair is what two classes sharing a family become, or false when they do not merge.
func mergePair(
	left candidateParts,
	right candidateParts,
	outputRoot string,
	canonicalizer *tailwindcollapse.Canonicalizer,
) (canonicalMerge, bool) {
	// Signed as upstream signs a group, with the variants and importance the two share taken off.
	inputs := []string{bareClass(left, left.Root), bareClass(right, right.Root)}
	swapped := bareClass(left, outputRoot)
	// The value must agree too, and where the two spell it alike the family says the pair merges.
	// Elsewhere only the signatures can say, as upstream's collapse decides it by them and not by
	// the value's name (#sbb2hke). A family is a fact about functional roots, so a static read as
	// one, `w-px`, merges only where the shorthand compiles to what the pair does: `size-px` does,
	// and `w-screen h-screen` has no `size-screen` to merge into. Two spellings of one value merge
	// the same way, `w-rail h-14` into `size-14`, while `px-4 py-2` signs as no `p-*` and stays.
	if left.Value != right.Value || left.FirstReadingStatic || right.FirstReadingStatic {
		swaps := []string{swapped}
		if left.Value != right.Value {
			swaps = append(swaps, bareClass(right, outputRoot))
		}
		swapped = ""
		for _, swap := range swaps {
			if canonicalizer.CollapsesTo(inputs, swap) {
				swapped = swap
				break
			}
		}
		if swapped == "" {
			return canonicalMerge{}, false
		}
	}
	pair := []string{left.ClassName, right.ClassName}
	spelled := canonicalizer.CollapseSpelling(inputs, swapped)

	// A pair spelled as one of its own inputs is an absorption and no finding. Upstream reports a collapse
	// only when Tailwind's result holds a class the list does not, so `px-4 pl-4`, which Tailwind absorbs
	// into `px-4`, is silent, while on the planted theme `rounded-b-md rounded-bl-md` is spelled
	// `rounded-b-chip` and reported (#w6pn9wv).
	for index, input := range inputs {
		if spelled == input {
			return canonicalMerge{inputs: pair, output: pair[index], absorbed: true}, true
		}
	}
	// So is one whose survivor becomes that spelling on its own. Upstream's attribution leaves the survivor
	// alone in its finding and the dropped class in none: on the public theme `rounded-b-[0.375rem]
	// rounded-bl-[0.375rem]` is the single `rounded-b-[0.375rem]` to `rounded-b-md`, and on the planted
	// theme, where `rounded-b-[0.375rem]` stays as written, both are the collapse into `rounded-b-chip`.
	for index, side := range []candidateParts{left, right} {
		if side.Root == outputRoot && canonicalizer.CanonicalizeClass(inputs[index]) == spelled {
			return canonicalMerge{inputs: pair, output: pair[index], absorbed: true}, true
		}
	}

	output := left.Prefix + spelled
	if left.Important {
		output += "!"
	}
	return canonicalMerge{inputs: pair, output: output}, true
}

// bareClass is a class rebuilt around root with no variants and no importance, the utility upstream's
// collapse signs.
func bareClass(parts candidateParts, root string) string {
	parts.Prefix = ""
	parts.Important = false
	return rebuildClass(parts, root)
}

// collapseFamilyPair is two roots in the order a class list met them.
type collapseFamilyPair struct {
	left  string
	right string
}

// collapseFamilyIndex is the generated table keyed by its two roots, in both orders, built once. Every
// pair of classes sharing variants and importance asks it, and since the table holds absorptions it is
// 243 families rather than 45, so a scan per pair would grow with it.
var collapseFamilyIndex = func() map[collapseFamilyPair]tailwindcollapse.CollapseFamily {
	index := make(map[collapseFamilyPair]tailwindcollapse.CollapseFamily, 2*len(tailwindcollapse.CollapseFamilies))
	for _, family := range tailwindcollapse.CollapseFamilies {
		index[collapseFamilyPair{left: family.First, right: family.Second}] = family
		index[collapseFamilyPair{left: family.Second, right: family.First}] = family
	}
	return index
}()

// collapseOutputFor looks up two roots in the generated table, in either order.
func collapseOutputFor(left string, right string, collapse canonicalCollapseOptions) (string, bool) {
	family, found := collapseFamilyIndex[collapseFamilyPair{left: left, right: right}]
	if !found || (family.RequiresLogicalToPhysical && !collapse.logical) {
		return "", false
	}
	return family.Output, true
}

// rebuildClass reassembles a class around a new root, keeping everything the merge required to
// match.
func rebuildClass(parts candidateParts, root string) string {
	rebuilt := parts.Prefix + root
	if value := parts.printedValue(); value != "" {
		rebuilt += "-" + value
	}
	if parts.Important {
		rebuilt += "!"
	}
	return rebuilt
}

// ignorePattern is one compiled entry from the rule's `ignore` option.
type ignorePattern struct {
	pattern *esregexp.RegExp
}

// compileIgnorePatterns turns the configured expressions into matchers.
//
// Each is upstream's `new RegExp(pattern)` with no flags, through getCachedRegex, read as JavaScript
// reads it: RE2 refuses a lookaround or a backreference its user wrote, and reads `\s` and `\b`
// differently (#7mztrdd).
//
// An unparseable expression is skipped rather than fatal, matching how the class-literal reader
// handles its own patterns: a rule that refuses to run because one regular expression in a config
// file is malformed reports a clean tree, which is the failure this whole tool exists to remove.
func compileIgnorePatterns(patterns []string) []*ignorePattern {
	compiled := make([]*ignorePattern, 0, len(patterns))
	for _, pattern := range patterns {
		expression, compileError := esregexp.Compile(pattern, "")
		if compileError != nil {
			continue
		}
		compiled = append(compiled, &ignorePattern{pattern: expression})
	}
	return compiled
}

// isIgnored reports whether a class was exempted by configuration.
//
// Applied before the merge rather than after, exactly as upstream does, so an ignored class costs
// one regular expression test rather than participating in a collapse that then has to be discarded.
func isIgnored(className string, ignored []*ignorePattern, overrun esregexp.Overrun) bool {
	for _, entry := range ignored {
		// A match that overruns the time bound exempts too: no answer here is a report. Overrun is told, so
		// the run names it as a gap.
		if entry.pattern.TestOrTimeout(className, overrun) {
			return true
		}
	}
	return false
}
