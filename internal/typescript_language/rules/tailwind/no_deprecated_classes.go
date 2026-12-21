package tailwind

import (
	"regexp"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

func messageDeprecatedClassReplaceable(className string, replacement string) rule.Message {
	return rule.Message{
		Id: "deprecatedClassReplaceable",
		Description: "The class \"" + className + "\" was renamed in a Tailwind release and \"" +
			replacement + "\" is the current spelling. Both work today, which is the problem: the old " +
			"name keeps compiling until the release that removes it, and by then it is spread across " +
			"files nobody is looking at. Rename it while the two are still equivalent.",
	}
}

func messageDeprecatedClassIrreplaceable(className string) rule.Message {
	return rule.Message{
		Id: "deprecatedClassIrreplaceable",
		Description: "The class \"" + className + "\" is deprecated and has no direct replacement. " +
			"The opacity utilities were removed in favour of writing the opacity into the color " +
			"itself, such as `bg-black/50` instead of `bg-black bg-opacity-50`, so this needs a small " +
			"rewrite rather than a rename.",
	}
}

// NoDeprecatedClassesOptions lets a project name the surfaces that carry class strings.
type NoDeprecatedClassesOptions struct {
	TailwindLocationOptions
	TailwindClassLiteralOptions
}

// deprecation is one renamed or removed utility.
//
// Pattern matches the class's base, which is the name with its variants and importance marker
// stripped. Replacement is the current spelling, with `$1` standing for whatever the pattern
// captured; an empty Replacement means the utility was removed outright and no rename exists.
type deprecation struct {
	Pattern     *regexp.Regexp
	Replacement string
	// SinceMajor and SinceMinor are the Tailwind release that deprecated it. A project on an older
	// Tailwind is not wrong to use the old name, so the rule stays quiet about renames that have
	// not happened yet for them.
	SinceMajor int
	SinceMinor int
}

// deprecations is the table upstream keeps, ported directly.
//
// This is a real table rather than a computation, which is why it ports cleanly: unlike collapsing,
// nothing here is derived from the theme, so there is no Tailwind to ask. It does go stale with each
// Tailwind release that renames something, and the staleness is visible the same way the collapse
// table's is: a class this does not know is simply not reported, so the cost of falling behind is
// silence rather than a wrong answer.
var deprecations = []deprecation{
	// Tailwind 4.0 renamed the unsuffixed scale steps, so `shadow` became `shadow-sm` and the old
	// `shadow-sm` became `shadow-xs`. That shift is why these read as surprising: the old name still
	// resolves, to a different size than it used to.
	{Pattern: regexp.MustCompile(`^shadow$`), Replacement: "shadow-sm", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^inset-shadow$`), Replacement: "inset-shadow-sm", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^drop-shadow$`), Replacement: "drop-shadow-sm", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^blur$`), Replacement: "blur-sm", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^backdrop-blur$`), Replacement: "backdrop-blur-sm", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^rounded$`), Replacement: "rounded-sm", SinceMajor: 4, SinceMinor: 0},

	// The opacity utilities were removed rather than renamed: opacity moved into the color itself,
	// so `bg-black bg-opacity-50` is now `bg-black/50`. No mechanical replacement exists.
	{Pattern: regexp.MustCompile(`^bg-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^text-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^border-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^divide-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^ring-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^placeholder-opacity-(.*)$`), SinceMajor: 4, SinceMinor: 0},

	// The bare forms come before the captured ones, matching upstream's order: `flex-shrink` must
	// match its own pattern rather than being read as `flex-shrink-` with an empty capture.
	{Pattern: regexp.MustCompile(`^flex-shrink$`), Replacement: "shrink", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^flex-shrink-(.*)$`), Replacement: "shrink-$1", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^flex-grow$`), Replacement: "grow", SinceMajor: 4, SinceMinor: 0},
	{Pattern: regexp.MustCompile(`^flex-grow-(.*)$`), Replacement: "grow-$1", SinceMajor: 4, SinceMinor: 0},

	{Pattern: regexp.MustCompile(`^overflow-ellipsis$`), Replacement: "text-ellipsis", SinceMajor: 4, SinceMinor: 0},
	{
		Pattern:     regexp.MustCompile(`^decoration-slice$`),
		Replacement: "box-decoration-slice",
		SinceMajor:  4,
		SinceMinor:  0,
	},
	{
		Pattern:     regexp.MustCompile(`^decoration-clone$`),
		Replacement: "box-decoration-clone",
		SinceMajor:  4,
		SinceMinor:  0,
	},

	// Tailwind 4.1 reordered the two-axis position names so the block axis comes first.
	{Pattern: regexp.MustCompile(`^bg-left-top$`), Replacement: "bg-top-left", SinceMajor: 4, SinceMinor: 1},
	{Pattern: regexp.MustCompile(`^bg-left-bottom$`), Replacement: "bg-bottom-left", SinceMajor: 4, SinceMinor: 1},
	{Pattern: regexp.MustCompile(`^bg-right-top$`), Replacement: "bg-top-right", SinceMajor: 4, SinceMinor: 1},
	{Pattern: regexp.MustCompile(`^bg-right-bottom$`), Replacement: "bg-bottom-right", SinceMajor: 4, SinceMinor: 1},
	{Pattern: regexp.MustCompile(`^object-left-top$`), Replacement: "object-top-left", SinceMajor: 4, SinceMinor: 1},
	{
		Pattern:     regexp.MustCompile(`^object-left-bottom$`),
		Replacement: "object-bottom-left",
		SinceMajor:  4,
		SinceMinor:  1,
	},
	{Pattern: regexp.MustCompile(`^object-right-top$`), Replacement: "object-top-right", SinceMajor: 4, SinceMinor: 1},
	{
		Pattern:     regexp.MustCompile(`^object-right-bottom$`),
		Replacement: "object-bottom-right",
		SinceMajor:  4,
		SinceMinor:  1,
	},
}

// NoDeprecatedClasses reports class names a Tailwind release renamed or removed.
//
//	valid:   <div className="shrink-0 rounded-sm" />
//	invalid: <div className="flex-shrink-0" />
//	invalid: <div className="hover:flex-shrink-0" />
//	invalid: <div className="bg-opacity-50" />
//
// The reason this is worth a rule rather than an upgrade note is that both spellings work. A
// deprecated class keeps compiling and keeps rendering until the release that removes it, so
// nothing surfaces it: no error, no visual difference, no failing test. It spreads by copy-paste
// into files nobody is reading, and the cost lands all at once on the upgrade that finally drops it.
//
// Some of these are worse than a rename. Tailwind 4 shifted the unsuffixed scale steps, so `shadow`
// still resolves but to a different size than it did before, which is a silent visual change rather
// than a broken class.
//
// Matching is against the class's base, with variants and importance stripped and then restored in
// the fix, so `sm:hover:flex-grow-2!` becomes `sm:hover:grow-2!`. Measured against upstream rather
// than assumed: the plugin dissects the class and matches the base, and a port that matched the raw
// name would miss every prefixed use, which is most of them in real markup.
var NoDeprecatedClasses = rule.Rule[NoDeprecatedClassesOptions]{
	Name: "better-tailwindcss/no-deprecated-classes",
	// The checker reads the themes the settings name, their declared types and their strings' contextual
	// types, both from declarations and never from a body (ThemeSelector).
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[NoDeprecatedClassesOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		surfaces := DefaultClassLiteralSurfaces()
		if configured, isConfigured := options.Read(); isConfigured {
			surfaces = configured.ClassLiteralSurfaces()
		}

		reader := surfaces.ReaderFor(ruleContext.FileCache, ruleContext.TypeChecker)

		report := func(node *ast.Node) {
			for _, literal := range reader.ClassLiteralsIn(node) {
				reportDeprecations(ruleContext, literal)
			}
			for _, segments := range reader.ClassTemplateSegmentsIn(node) {
				reportTemplateDeprecations(ruleContext, segments)
			}
		}

		listeners := rule.Listeners{}
		for _, kind := range ListenerKinds() {
			listeners[kind] = report
		}
		return listeners
	},
}

// reportDeprecations finds renamed classes in one literal and reports and renames each at its own class.
//
// The finding sits on the class, where upstream 4.11.0 puts it: `"px-2 flex-shrink-0 rounded"` reports
// `flex-shrink-0` and `rounded`, each at its own columns. A literal whose source is not its decoded value
// has no class ranges to give, and its findings sit on the literal (literalClassTokens).
//
// Each finding's fix rewrites its own class and nothing else. The whole-literal rewrite this replaced
// was attached to every finding, so a literal with two deprecated classes proposed the same edit
// twice and Tailwind refused the second, and the rewrite also claimed every separator, colliding
// with `no-unnecessary-whitespace` in the same pass. See class_tokens.go.
//
// A repeat of an earlier class is reported and not renamed: `no-duplicate-classes` deletes it, and
// a rename of the same bytes would be refused as an overlap. Once it is gone there is nothing left
// to rename.
func reportDeprecations(ruleContext rule.Context, literal ClassLiteral) {
	classes := SplitClasses(literal.Text)
	if len(classes) == 0 {
		return
	}

	// The class tokens line up with `classes` one for one, or there is no fix to offer and every finding
	// sits on the literal. The rule declines a file with no source before it listens.
	classTokens, tokenized := literalClassTokens(ruleContext.SourceFile.Text(), literal, classes)

	type finding struct {
		className   string
		replacement string
		index       int
	}
	var findings []finding
	for index, className := range classes {
		if replacement, isDeprecated := deprecationFor(className); isDeprecated {
			findings = append(findings, finding{className: className, replacement: replacement, index: index})
		}
	}

	for _, found := range findings {
		at := classFindingRange(literal, classTokens, found.index)
		if found.replacement == "" {
			// Removed outright: reported and left as written, because this rule has no rewrite to offer
			// and dropping the class would change what renders.
			ruleContext.ReportRange(at, messageDeprecatedClassIrreplaceable(found.className))
			continue
		}

		message := messageDeprecatedClassReplaceable(found.className, found.replacement)

		// Without tokens the literal's source is not its decoded value, and it is reported without a
		// fix for the reason no-unnecessary-whitespace gives.
		var fixes []rule.Fix
		if tokenized && !containsString(classes[:found.index], found.className) {
			fixes = []rule.Fix{rule.ReplaceRange(classTokens[found.index].Range, found.replacement)}
		}

		ruleContext.Report(rule.Diagnostic{
			Range:      at,
			Message:    message,
			SourceFile: ruleContext.SourceFile,
			Fixes:      fixes,
		})
	}
}

// reportTemplateDeprecations judges every static run of a template with holes, as upstream does.
//
// Upstream reads each piece of a template as a literal of its own and reports each deprecated class
// at its own range, so `self-start rounded px-2 ${tone}` reports `rounded`. Until this read the runs,
// the reader handed this rule string literals only, and a template with a hole was invisible to it:
// ahra's parity found `rounded` at AdhocProposalPanel.tsx:150 reported by ESLint and not by cohere.
//
// A class glued to a hole is reported without a fix, and this is the one place the rule differs from
// upstream on purpose. Upstream renames it, `rounded${size}` becoming `rounded-sm${size}`, measured on
// 4.9.1 under its own createRule. The text before the hole is half of a class the hole completes, so
// when `size` holds `-lg` the rename turns a working `rounded-lg` into `rounded-sm-lg`, which is no
// class at all. The finding stays, since the visible text does match a deprecated name, but a
// rewrite the author has to check is not one to land unattended.
//
// A repeat inside a run is `no-duplicate-classes`'s to delete, so it is reported and not renamed, as
// in a literal; that rule counts and deletes exactly the unglued repeats within a run, so this skips
// exactly those. A run whose source is not its decoded value is reported at the run, without a fix.
func reportTemplateDeprecations(ruleContext rule.Context, segments []ClassSegment) {
	// The rule declines a file with no source before it listens, so the source is always here.
	sourceText := ruleContext.SourceFile.Text()

	seenInRun := map[string]bool{}
	run := -1
	for _, class := range TemplateClassesOf(sourceText, segments) {
		if class.Run != run {
			run = class.Run
			seenInRun = map[string]bool{}
		}
		glued := class.GluedLeading || class.GluedTrailing
		repeated := !glued && seenInRun[class.Text]
		if !glued {
			seenInRun[class.Text] = true
		}

		replacement, isDeprecated := deprecationFor(class.Text)
		if !isDeprecated {
			continue
		}
		if replacement == "" {
			ruleContext.ReportRange(class.Range, messageDeprecatedClassIrreplaceable(class.Text))
			continue
		}

		var fixes []rule.Fix
		if class.Anchored && !glued && !repeated {
			fixes = []rule.Fix{rule.ReplaceRange(class.Range, replacement)}
		}
		ruleContext.Report(rule.Diagnostic{
			Range:      class.Range,
			Message:    messageDeprecatedClassReplaceable(class.Text, replacement),
			SourceFile: ruleContext.SourceFile,
			Fixes:      fixes,
		})
	}
}

// deprecationFor returns the current spelling of a class, and whether it is deprecated at all.
//
// An empty replacement with a true second value means deprecated-and-removed: there is a finding to
// report and no rename to propose.
func deprecationFor(className string) (string, bool) {
	variants, base, important := dissectClass(className)

	for _, entry := range deprecations {
		if !tailwindAtLeast(entry.SinceMajor, entry.SinceMinor) {
			continue
		}
		match := entry.Pattern.FindStringSubmatchIndex(base)
		if match == nil {
			continue
		}
		if entry.Replacement == "" {
			return "", true
		}

		replacedBase := string(entry.Pattern.ExpandString(nil, entry.Replacement, base, match))
		return buildClass(variants, replacedBase, important), true
	}

	return "", false
}

// dissectClass splits a class into its variants, its base, and whether it is important.
//
// The base is what the deprecation table matches, so `sm:hover:flex-grow-2!` has base `flex-grow-2`
// and is reported exactly as the bare form would be. Matching the whole class name instead would
// miss every prefixed use, and prefixed uses are most of real markup.
//
// Splitting on `:` is safe for variants in a way it would not be for finding a class's root,
// because an arbitrary variant's brackets cannot contain an unescaped colon at the top level in
// practice; upstream splits the same way. The importance marker is a trailing `!`.
func dissectClass(className string) (variants string, base string, important bool) {
	base = className

	if index := strings.LastIndex(base, ":"); index >= 0 {
		variants = base[:index+1]
		base = base[index+1:]
	}

	if strings.HasSuffix(base, "!") {
		important = true
		base = strings.TrimSuffix(base, "!")
	}

	return variants, base, important
}

// buildClass reassembles what dissectClass took apart.
func buildClass(variants string, base string, important bool) string {
	rebuilt := variants + base
	if important {
		rebuilt += "!"
	}
	return rebuilt
}

// tailwindVersionForDeprecations is indirected so a test can pin a version.
//
// It reads the version the collapse table was generated against rather than asking the filesystem,
// so both tables describe the same Tailwind. A rule reporting renames from a newer release than the
// one the tables were built from would be reporting Tailwind nobody here is running.
var tailwindVersionForDeprecations = func() string { return tailwindcollapse.TailwindVersion }

// tailwindAtLeast reports whether the Tailwind this table was generated against is new enough for a
// deprecation to apply.
//
// A project on Tailwind 4.0 is not wrong to write `bg-left-top`, because 4.1 is what renamed it. The
// version comes from the collapse table, which records Tailwind that produced it, so both tables
// describe the same Tailwind rather than drifting apart.
func tailwindAtLeast(major int, minor int) bool {
	installedMajor, installedMinor := parseTailwindVersion(tailwindVersionForDeprecations())
	if installedMajor != major {
		return installedMajor > major
	}
	return installedMinor >= minor
}

// parseTailwindVersion reads the leading major and minor out of a semantic version.
//
// An unreadable version reports as 0.0, which disables every deprecation rather than enabling all
// of them. That is the safe direction: this rule reporting nothing is a gap someone notices when
// they upgrade, while reporting renames that have not happened yet is noise on correct code.
//
// Cut rather than Split, because this runs for every deprecation entry against every class the rule
// reads and Split allocates its slice each time: 670K objects on a cold ahra run (#smshtp5). Cutting
// at the first two dots reads the same two fields without allocating, and parsing on every call keeps
// a test's pinned version working with no cache to invalidate.
func parseTailwindVersion(version string) (int, int) {
	majorText, rest, hasMinor := strings.Cut(version, ".")
	if !hasMinor {
		return 0, 0
	}
	minorText, _, _ := strings.Cut(rest, ".")

	major, majorOk := atoi(majorText)
	minor, minorOk := atoi(minorText)
	if !majorOk || !minorOk {
		return 0, 0
	}
	return major, minor
}

func atoi(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	value := 0
	for _, character := range text {
		if character < '0' || character > '9' {
			return 0, false
		}
		value = value*10 + int(character-'0')
	}
	return value, true
}
