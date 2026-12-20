package tailwind

import (
	"regexp"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// tailwindNoPhysicalDirectionText is the rule's message, whose wording lives in
// `policy/messages/typescript/tailwind-no-physical-direction.json`.
var tailwindNoPhysicalDirectionText = policy.MessageOf("structure/tailwind-no-physical-direction", "useLogicalClass")

// messagePhysicalDirection names both the class and its replacement.
//
// The replacement is the whole value of the finding here. "Use a logical class" sends the reader to
// documentation; "use `ms-4` instead of `ml-4`" is the edit.
func messagePhysicalDirection(original string, replacement string) rule.Message {
	return rule.Message{
		Id: tailwindNoPhysicalDirectionText.Id,
		Description: tailwindNoPhysicalDirectionText.Render(
			map[string]string{"original": original, "replacement": replacement},
		),
	}
}

// directionMapping is one physical class family and how to rewrite it.
//
// Expressed as a prefix match rather than a regular expression, which the original uses. The
// patterns are all anchored and all of the form "known prefix, then a value", so matching a prefix
// and keeping the remainder produces the same answer while staying readable and avoiding a regex
// compile per class per literal on a 139,000-literal tree.
type directionMapping struct {
	// prefix is what the class starts with, after any negative sign.
	prefix string

	// replacement is what that prefix becomes.
	replacement string

	// exact marks a mapping that matches the whole class rather than a prefix, so `border-l`
	// becomes `border-s` while `border-left-thing` is left alone.
	exact bool

	// negatable marks the families the original allows a leading `-` on. The distinction is the
	// original's rather than ours: it writes `^(-?)ml-(.+)$` for margins and `^border-l-(.+)$` with
	// no negative group for borders, so `-border-l-2` is not a violation to the gate even though it
	// would be to a rule that treated every family alike.
	negatable bool
}

// physicalToLogical is the mapping table, in the original's order.
//
// Order matters for the exact entries: `border-l` must be tested before `border-l-` would match, and
// both are present because the original lists them separately. Testing the exact form first is what
// makes `border-l` become `border-s` rather than `border-s-` with an empty value.
var physicalToLogical = []directionMapping{
	{prefix: "ml-", replacement: "ms-", negatable: true},
	{prefix: "mr-", replacement: "me-", negatable: true},
	{prefix: "pl-", replacement: "ps-", negatable: true},
	{prefix: "pr-", replacement: "pe-", negatable: true},
	{prefix: "text-left", replacement: "text-start", exact: true},
	{prefix: "text-right", replacement: "text-end", exact: true},
	{prefix: "left-", replacement: "start-", negatable: true},
	{prefix: "right-", replacement: "end-", negatable: true},
	{prefix: "border-l", replacement: "border-s", exact: true},
	{prefix: "border-l-", replacement: "border-s-"},
	{prefix: "border-r", replacement: "border-e", exact: true},
	{prefix: "border-r-", replacement: "border-e-"},
	{prefix: "rounded-l", replacement: "rounded-s", exact: true},
	{prefix: "rounded-l-", replacement: "rounded-s-"},
	{prefix: "rounded-r", replacement: "rounded-e", exact: true},
	{prefix: "rounded-r-", replacement: "rounded-e-"},
	{prefix: "scroll-ml-", replacement: "scroll-ms-"},
	{prefix: "scroll-mr-", replacement: "scroll-me-"},
	{prefix: "scroll-pl-", replacement: "scroll-ps-"},
	{prefix: "scroll-pr-", replacement: "scroll-pe-"},
}

// NoPhysicalDirectionOptions are the better-tailwindcss settings this rule reads, the ones its siblings read:
// where the project's stylesheet is, and the attributes, callees, tags and variables that carry classes.
// A project sets them once, in settings["better-tailwindcss"], and every rule judging classes agrees on them.
type NoPhysicalDirectionOptions struct {
	TailwindLocationOptions
	TailwindClassLiteralOptions
}

// NoPhysicalDirection reports a Tailwind class that names left or right instead of start or end.
//
//	valid:   <div className="ms-4 text-start" />
//	valid:   <div className="rtl:ml-4" />          direction-aware on purpose
//	invalid: <div className="ml-4" />
//	invalid: <div className="md:hover:text-left" />
//
// Ported from `structure/tailwind-no-physical-direction`.
//
// # Only classes, where Tailwind is the design system
//
// A string is judged as a class list only where both of these hold, and anywhere else the rule is
// quiet:
//
//   - Tailwind is the project's design system: its stylesheet is found as the better-tailwindcss
//     rules find it (DesignSystemForProgramAt, at the location the settings name), and `tailwindcss`
//     resolves. A project with neither has no Tailwind classes to judge, even in a `className`.
//   - The string sits where classes go: a value the class-literal reader finds under the settings'
//     attributes, callees, tags and variables, upstream's defaults where the settings name none. That
//     is the same reading every better-tailwindcss rule makes, so this rule judges exactly the strings
//     they do.
//
// Both gates exist because the rule once visited every string and template literal in the file, and
// a library below Structure, with no Tailwind and no class attribute anywhere, had its tests' strings
// read as classes: an npm package's name, `'left-pad'`, and a test title about right-to-left text.
// The shape test below keeps prose out, but a single hyphenated word has the shape of a class.
//
// A class string the settings do not name, such as a bare entry in a theme object's array, is not
// judged. A project whose classes sit there names the variable in settings["better-tailwindcss"],
// which every rule in this package then reads alike.
//
// A design system that was found and failed to build still opens the gate: the stylesheet is there,
// so Tailwind is the design system, and this rule reads none of what the build produces. Declining
// over it is the better-tailwindcss rules' job, which do read it.
//
// Within a class position, the original's shape test still applies, reproduced exactly: a string
// qualifies if any of its space-separated tokens looks like a Tailwind class.
//
// # Prefixes strip, and two of them exempt
//
// `md:hover:ml-4` is a violation and `rtl:ml-4` is not. A variant prefix does not change what the
// class does, so the base is what gets tested; but `rtl:` and `ltr:` are the author saying the
// physical side is the point, which is the one case where a physical class is correct.
//
// # A centered anchor is left alone
//
// `left-1/2 -translate-x-1/2` puts the element's middle on its container's middle, which is the same
// place in either reading direction, so the physical `left` is correct there and its logical twin is
// not: `start-1/2` is `right: 50%` in a right-to-left locale, and the physical translate would then
// pull the element off center. So a 50% anchor (`left-1/2`, `left-[50%]`) beside a translate that
// pulls back by half the element's own width on the x axis (`-translate-x-1/2`, `-translate-1/2`, or
// their `[50%]` and `[-50%]` spellings) in the same string is not reported. `right-1/2` centers with
// the positive translate, so it pairs with `translate-x-1/2` and not with the negative one, which
// leaves it off center. A variant-prefixed anchor pairs only with a translate under the same variants,
// because `md:left-1/2` beside a bare translate is centered at one width and not at another.
//
// The pair must sit in one string: the rule reads each literal on its own, and a translate written in
// another argument or hidden in a custom utility is not something it can see.
//
// # The namespace is `structure`, not `better-tailwindcss`, and the difference is load-bearing
//
// This is one of our own rules, named `structure/tailwind-no-physical-direction`, the name Structure's own
// ESLint rule carried. The `better-tailwindcss` package ships no such rule; its nearest equivalent is
// `enforce-logical-properties`, a different rule that is not enabled here. Only that package's
// `settings` block appears in the config, which this rule reads as its siblings do, and that is what
// makes the namespace look shared.
//
// The name matters because a disable comment names a rule. The directives written for this rule
// match it only under this exact name; a rule registered under any other would ignore every one of
// them and report sites their authors had already decided about, as extra findings rather than an
// error.
var NoPhysicalDirection = rule.Rule[NoPhysicalDirectionOptions]{
	Name: "structure/tailwind-no-physical-direction",
	// The checker reads the themes the settings name, their declared types and their strings' contextual
	// types, both from declarations and never from a body (ThemeSelector).
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	// The design system's location, read through the recording file system (DesignSystemFileSystem), so
	// a stylesheet that appears or goes re-runs the rule on files that did not change.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem,
	Run: func(ruleContext rule.Context, options rule.Given[NoPhysicalDirectionOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}
		// An Adamic `.a` file is checked as the `.ts` it is (#kwt1htp).
		fileName := ruleContext.SourceFile.FileName()
		if !strings.HasSuffix(source_name.TreatedAs(tspath.GetBaseFileName(fileName.AsString())), ".ts") &&
			!strings.HasSuffix(fileName.AsString(), ".tsx") {
			return nil
		}

		// Read before the design system is resolved, as no-unknown-classes reads it: a run that skips
		// for want of a Tailwind entry point must still reach it, or the registry's decoder agreement
		// check never looks at this rule (#zwd43jn).
		configured, isConfigured := options.Read()

		// The first gate: Tailwind is this project's design system.
		if ruleContext.Program == nil {
			return nil
		}
		designSystem := DesignSystemForProgramAt(ruleContext.Program, configured.Location())
		if designSystem.Error != nil && skipWithoutTailwind(ruleContext, designSystem.Error) {
			return nil
		}

		// The second gate: the string sits where the settings say classes go.
		surfaces := DefaultClassLiteralSurfaces()
		if isConfigured {
			surfaces = configured.ClassLiteralSurfaces()
		}
		reader := surfaces.ReaderFor(ruleContext.FileCache, ruleContext.TypeChecker)

		// Each run of static class text is judged on its own: a plain string, a string in a conditional's
		// branch or an array, and each piece of a template between its holes, since `flex ${x} ml-4` holds
		// a class after the first interpolation that a reading of the head alone would miss.
		report := func(node *ast.Node) {
			for _, segment := range reader.ClassSegmentsIn(node) {
				for _, violation := range physicalDirectionViolationsIn(segment.Text) {
					ruleContext.ReportRange(
						segment.Range,
						messagePhysicalDirection(violation.original, violation.replacement),
					)
				}
			}
		}

		listeners := rule.Listeners{}
		for _, kind := range ListenerKinds() {
			listeners[kind] = report
		}
		return listeners
	},
}

// physicalDirectionViolation is one offending class and what it should become.
type physicalDirectionViolation struct {
	original    string
	replacement string
}

// physicalDirectionViolationsIn scans a space-separated class string.
func physicalDirectionViolationsIn(classString string) []physicalDirectionViolation {
	if classString == "" || !looksLikeTailwindClasses(classString) {
		return nil
	}

	tokens := text.WhitespaceFields(classString)
	translates := halfWidthTranslatesIn(tokens)

	var violations []physicalDirectionViolation
	for _, token := range tokens {
		base, prefixes := splitVariantPrefixes(token)

		// `rtl:` and `ltr:` are the author saying the physical side is deliberate.
		if isDirectionAware(prefixes) {
			continue
		}

		// A 50% anchor pulled back by half the element's width is centering, the same in both directions.
		if pullsBack, isAnchor := centeringPullFor(base); isAnchor &&
			translates[halfWidthTranslate{variants: strings.Join(prefixes, ":"), pullsBack: pullsBack}] {
			continue
		}

		replacement, matched := logicalReplacementFor(base)
		if !matched {
			continue
		}
		if len(prefixes) > 0 {
			replacement = strings.Join(prefixes, ":") + ":" + replacement
		}
		violations = append(violations, physicalDirectionViolation{original: token, replacement: replacement})
	}
	return violations
}

// halfWidthTranslate is an x-axis translate by half the element's own width, under its variants.
type halfWidthTranslate struct {
	// variants is the class's variant prefixes joined by `:`, empty for a bare class.
	variants string
	// pullsBack is true for -50%, which moves the element left by half its width.
	pullsBack bool
}

// halfWidthTranslatesIn is every x-axis half-width translate among a string's classes.
//
// `translate-1/2` moves both axes and counts here, because its x half is the one that centers. A
// `translate-y-` class moves nothing on the x axis, so it never matches: its value starts with `y-`.
func halfWidthTranslatesIn(tokens []string) map[halfWidthTranslate]bool {
	var translates map[halfWidthTranslate]bool
	for _, token := range tokens {
		base, prefixes := splitVariantPrefixes(token)
		negative := strings.HasPrefix(base, "-")
		body := strings.TrimPrefix(base, "-")
		value, isTranslate := strings.CutPrefix(body, "translate-x-")
		if !isTranslate {
			value, isTranslate = strings.CutPrefix(body, "translate-")
		}
		if !isTranslate {
			continue
		}
		var pullsBack bool
		switch {
		case value == "1/2" || value == "[50%]":
			pullsBack = negative
		// `-translate-x-[-50%]` is two negatives, a push forward that no one writes on purpose, so only the
		// unsigned `[-50%]` reads as a pull back.
		case value == "[-50%]" && !negative:
			pullsBack = true
		default:
			continue
		}
		if translates == nil {
			translates = map[halfWidthTranslate]bool{}
		}
		translates[halfWidthTranslate{variants: strings.Join(prefixes, ":"), pullsBack: pullsBack}] = true
	}
	return translates
}

// centeringPullFor is the translate that centers a 50% anchor: `left-1/2` needs the element pulled back
// by half its width, `right-1/2` pushed forward by it. Any other class, a negative anchor included, is
// not an anchor.
func centeringPullFor(class string) (pullsBack bool, isAnchor bool) {
	switch class {
	case "left-1/2", "left-[50%]":
		return true, true
	case "right-1/2", "right-[50%]":
		return false, true
	}
	return false, false
}

// logicalReplacementFor rewrites one bare class, or reports that it is not a physical one.
func logicalReplacementFor(class string) (string, bool) {
	negative := ""
	body := class
	if strings.HasPrefix(body, "-") {
		negative = "-"
		body = body[1:]
	}

	for _, mapping := range physicalToLogical {
		if mapping.exact {
			if body != mapping.prefix {
				continue
			}
			// An exact mapping carries no value, so a leading `-` has nothing to attach to and the
			// original's pattern for these families has no negative group at all. `-text-left` is
			// therefore not a violation to the gate, and reproducing that is parity.
			if negative != "" {
				continue
			}
			return mapping.replacement, true
		}

		if !strings.HasPrefix(body, mapping.prefix) {
			continue
		}
		value := body[len(mapping.prefix):]
		// The original's patterns end in `(.+)`, which requires at least one character. A bare
		// `ml-` matches the prefix and has nothing after it, so it is not a violation.
		if value == "" {
			continue
		}
		if negative != "" && !mapping.negatable {
			continue
		}
		return negative + mapping.replacement + value, true
	}
	return "", false
}

// splitVariantPrefixes separates a class from its variant prefixes: `md:hover:ml-4`.
func splitVariantPrefixes(token string) (string, []string) {
	parts := strings.Split(token, ":")
	if len(parts) == 1 {
		return token, nil
	}
	return parts[len(parts)-1], parts[:len(parts)-1]
}

// isDirectionAware reports an `rtl:` or `ltr:` variant among the prefixes.
func isDirectionAware(prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix == "rtl" || prefix == "ltr" {
			return true
		}
	}
	return false
}

// looksLikeTailwindClasses is the original's shape test, reproduced as the same regular expression.
//
// The rule reads every string in the file, so something has to keep it away from prose, paths and
// identifiers. The original decides with this expression over each token and accepts the string if
// any token matches.
//
// # Written as a regex on purpose, after a hand-written scan of the same grammar was wrong
//
// The first version of this was a hand-rolled scan, on the reasoning that a regex per token across
// 139,000 literals would be expensive. It disagreed with the original on the most ordinary input
// there is: `ml-4` did not qualify, because the scan mis-split the value at the first dash rather
// than the last. The rule would have reported nothing at all, and every fixture written to the same
// misunderstanding would have passed.
//
// The lesson is cheaper than the bug: a grammar that already exists as a tested expression should be
// ported as that expression. Go compiles it once at package load, and the cost is a match against a
// token rather than a compile.
var tailwindClassPattern = regexp.MustCompile(`^-?(?:[a-z]+:)*(?:[a-z]+-)?[a-z]+(?:-[a-z0-9.\[\]/]+)?$`)

func looksLikeTailwindClasses(classString string) bool {
	for _, token := range text.WhitespaceFields(classString) {
		if tailwindClassPattern.MatchString(token) {
			return true
		}
	}
	return false
}
