package schema

import (
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/settings/our_tiers"
)

// The prose a person reads about each key. The keys themselves come from the loader; the test refuses a
// key here the loader does not accept, and a key the loader accepts that is not here.

var topLevelDescriptions = map[string]string{
	"extends": "What this file builds on: a path to another settings file, relative to this one, or a rule " +
		"set cohere carries, named cohere:<name>, or a list of them applied in order. Their rules, overrides " +
		"and ignore patterns apply first and this file's after, so a shared tier holds most of the " +
		"configuration and a project states only what differs. A base two entries share is read once, " +
		"outermost. A project's own file that leaves it out takes the sets of the library of ours its " +
		"tsconfig's paths reach, when they reach one; written, even as an empty list, it is taken whole and " +
		"nothing is looked up.",

	"rules": "Each rule's severity, or [severity, ...options] for a rule that takes options. Inside our tiers (a " +
		"chain extending a cohere:system-inc set), a rule this file sets differently from the file it extends must " +
		"be named under departures with the reason, and a rule it turns off otherwise says why under reasons. " +
		"Outside them, turning a rule off needs no reason, and coverage counts each unreasoned off by rule.",

	"departures": "For each rule this file sets differently from the file it extends, the reason why, in a " +
		"sentence. Required inside our tiers, optional outside them. cohere reports every departure on every run, " +
		"so it stays visible rather than becoming a quiet exception. An entry for a rule this file sets as the file " +
		"it extends does is a finding, which cohere --fix takes out, and one for a rule it doesn't set is refused.",

	"reasons": "For each rule this file turns off in its own rules, why, in a sentence. Required inside our tiers, " +
		"where cohere refuses to load an off no file explains, and optional outside them. cohere prints the reason " +
		"beside the rule wherever coverage names it, so an off reads as a decision rather than an allowance. An off " +
		"that departs from the file it extends says why under departures instead. An entry for a rule this file " +
		"does not turn off is refused.",

	"overrides": "Blocks that change rules for the paths their globs match, applied in order after the base " +
		"rules, a later block winning.",

	"cohere": "The cohere releases this project accepts, as an npm-style range (\"^1.0.0\", \"~1.4.2\", " +
		"\">=1.2.0 <2.0.0\"). A release outside it refuses to run and names both versions, since rule names, options " +
		"and sets are part of a release's contract. Only the project's own file may pin, never a file it extends.",

	"project": "What this project is: \"Application\", which nothing outside it imports, or \"Library\", whose " +
		"files other projects import, so its own program holds only some of their importers. A rule that judges a " +
		"file by who imports it reads this: the test material rule judges a single file of test support only in an " +
		"application, and a library's run says it left them unjudged. Application when absent. Only the project's " +
		"own file may declare it, never a set or a file it extends.",

	"ignorePatterns": "Paths cohere never checks and the formatter never offers, one list for both, as globs " +
		"relative to the directory of the settings file cohere reads first: * within a path segment, ** across " +
		"any number of segments, ? one character, {a,b} alternation. A file's patterns follow those of the " +
		"file it extends. An entry is a glob, or an object naming the glob and why: in a chain extending a " +
		"cohere:system-inc set, and in every set cohere carries, each entry gives a reason, as an off does. " +
		"--verbose lists every entry with its reason, kind, file and how many paths it matched, and --json " +
		"carries the same. An entry a settings file writes that matches nothing fails the run, as an unused " +
		"disable directive does, so delete it, unless its kind is Generated: build output may not exist yet.",

	"plugins": "Rule namespaces whose rules apply without a rules entry naming them, at warn, as an oxlint " +
		"plugins declaration does. A rules entry still sets any of them explicitly.",

	"jsPlugins": "Accepted and ignored: paths to the JavaScript rule implementations oxlint loads. cohere's " +
		"rules are compiled in, so there is nothing to load.",

	"go": "Which of cohere-go's rules run, and how strictly, read from the file beside go.work or go.mod, or the " +
		"one --lint-configuration names. Its rules map each cohere-go/<rule> to a severity (error, warn, warning or " +
		"off, exactly as written) or [severity, options] with one options object. Its departures state why a rule is " +
		"loosened past its standard value: an option looser than the standard value, as a " +
		"cohere-go/consistency-no-long-file max above 2,000, runs only beside a departure for its rule with a " +
		"reason, and a departure for a rule whose options loosen nothing is refused. Its reasons say why each rule " +
		"it turns off is off, in a sentence: required when a module the root governs is ours, its path under " +
		our_tiers.ModulePrefix + ", and optional " +
		"outside, and coverage prints each beside its rule. Its targets add platforms, each GOOS/GOARCH, to the " +
		"ones the files name and the host's, so a file whose constraint only rules platforms out is checked under " +
		"one, and a pair the toolchain does not target is refused. With no go block, every Go rule runs at error " +
		"and every run says so. A rule name the language does not know, any key besides rules, departures, reasons " +
		"and targets, and a " +
		"format key are refused: " +
		"gofmt is the standard format for Go and is not configured. The TypeScript linter leaves this block alone.",

	"output": "How a run prints, for this repository. phases: true puts where the time went (graph, fix, format, " +
		"types, lint) first in the footer's parentheses, as --phases does. Read only from the file cohere reads " +
		"first, and a key outside this block's is refused.",

	"runtimes": "The runtimes this project's TypeScript runs in, each named in PascalCase (WebBrowser, Node), no " +
		"two differing in case alone, with the tsconfig it is type-checked under and the roots of its program. Each " +
		"runtime's program reports the type errors of every project file it holds and type-checks, and each such " +
		"error names the runtimes that found it; the project's own tsconfig reports the rest. Each runtime lints " +
		"the files it loads at run time, and the project's own tsconfig lints the rest; fixes still read the " +
		"project's own tsconfig alone. A runtime whose roots match no file this file governs and leaves " +
		"checked is refused; one that roots none of a project's files, but some elsewhere, is noted in that project " +
		"and left unchecked there, and so is one whose tsconfig type-checks none of the files it holds. At least one " +
		"runtime when written. Only the project's own file may write it, never a file it extends or a set.",

	"settings": "Per-plugin settings, read for better-tailwindcss: its rules read settings[\"better-tailwindcss\"] " +
		"(or \"eslint-plugin-better-tailwindcss\") between their defaults and their own options, as upstream does, " +
		"so entryPoint, attributes, callees and variables written here reach every Tailwind rule. entryPoint may be " +
		"an ordered list of candidate stylesheets here, the first that exists read. A key no rule " +
		"reads, or a namespace for another plugin, is refused by name. A file another extends may carry them too, " +
		"a set included, and a file's block for a namespace replaces the inherited one whole.",

	FormatKey: "The formatter's options and the format ignore list. With no block anywhere in the chain, cohere " +
		"formats with the standard format, the block " + format_options.NexusTierSetName + " carries. Outside our " +
		"tiers, the most derived settings file with a block decides, applied over Prettier's defaults, so {} means " +
		"Prettier's defaults, and its ignore replaces the standard list when it has one. In a chain extending a " +
		"cohere:system-inc set, only the Nexus tier holds this block, and a format key in any other file is " +
		"refused, naming the file. An option outside this list is refused rather than ignored.",

	SwiftKey: "cohere-swift's rules, read by cohere-swift itself: under rules, each Swift rule's severity, " +
		"error, warning or off, or an array of one and, for a rule that reads options, an object of them, which may " +
		"only make the rule stricter: cohere-swift/file-length reads max, at or below the standard 2,000 lines. An " +
		"option a rule does not read is refused by name. Every rule the block does not name runs at error. " +
		"The language reads the block from the settings file beside a Swift project's root (its " +
		"Package.swift, project.yml or .xcodeproj), or the file --lint-configuration names, and never follows " +
		"extends, so a block in a file another extends, or beside no Swift project, is refused by name. Formatting " +
		"is not configured here: Swift has one standard format, and a format key in this block is refused.",
}

var runtimeDescriptions = map[string]string{
	"configuration": "The runtime's tsconfig, a path relative to this file, which must exist. The runtime's files " +
		"are type-checked under its globals.",
	"roots": "What roots the runtime's program: a glob, relative to the directory of the settings file cohere " +
		"reads first, or { directive } for each file whose prologue holds that directive.",
	"directive": "A directive (use client) whose presence in a file's prologue makes the file a root.",
}

var ignoreEntryDescriptions = map[string]string{
	"pattern": "The paths the entry ignores, as a glob.",
	"reason":  "Why these paths are never checked, in a sentence. Required in our tiers and in cohere's sets.",
	"kind": "What the paths are: Input, data a program reads as it was given; Generated, written by a tool; " +
		"ThirdParty, somebody else's code.",
	"check": "A check that still reads the ignored paths: Types, the type check, whose errors in them are still " +
		"reported while they are never linted or formatted. Without it an ignored path is never checked at all, " +
		"and where both kinds of entry match a path, the one naming Types keeps it.",
}

var overrideDescriptions = map[string]string{
	"files": "The paths the block applies to, as globs relative to the directory of the settings file cohere " +
		"reads first. A pattern that matches no file is refused, so a misspelled glob cannot pass as a no-op.",
	"rules": "Rule settings for the matched paths, in the same shape as the top-level rules.",
	"reason": "Why the block exists. cohere prints every reason on every run, so a block standing in for " +
		"unfinished work stays visible until that work lands. Required for a block that names rulesFrom.",
	"rulesFrom": "Sets cohere carries, each named cohere:<name>, that the matched paths are linted by alone: the " +
		"rules each set configures, as it configures them on its own, overrides included, and every other rule " +
		"off. The block's own rules apply after. The type check and format are untouched. cohere counts the " +
		"narrowed files on every run.",
}

var formatDescriptions = map[string]string{
	"printWidth":      "The line width the printer wraps at.",
	"tabWidth":        "Spaces per indentation level.",
	"useTabs":         "Indent with tabs rather than spaces.",
	"semi":            "End statements with semicolons.",
	"singleQuote":     "Prefer single quotes for strings.",
	"trailingComma":   "Where multi-line lists keep a trailing comma.",
	"bracketSpacing":  "Spaces inside object braces: { a } rather than {a}.",
	"bracketSameLine": "Put the > of a multi-line JSX element at the end of its last line.",
	"arrowParens":     "Parenthesize a sole arrow-function parameter always, or avoid it where possible.",
	"endOfLine":       "Line endings. Only lf is supported.",
	"ignore": "Paths no repository formats, read as lines of an ignore file: a bare name matches at any " +
		"depth, a trailing slash a directory, and a glob without a slash the file's base name. The format " +
		"walk reads it after .gitignore and before the project's ignorePatterns.",
}
