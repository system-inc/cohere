// Package library_sets writes the carried sets that judge our libraries from their own roots (#c8hbhd2):
// cohere:system-inc/nexus, cohere:system-inc/nexus-project, cohere:system-inc/base-library and
// cohere:system-inc/structure-library. Each is the strictest reading of what the repositories that vendor the library
// already hold its code to: the union of every rule any consumer chain turns on for the library's files, the stricter
// option kept where two chains disagree, but for the rules Offs turns off, each with why. Written by a generator from
// the consumer sets, never by hand, so a rule a consumer set turns on later cannot drift out of the library's set: the
// test beside this file recomputes them and fails until they are written again.
package library_sets

// ConsumerChain is the sets a consumer repository's settings put over a library's code, in its `extends` order.
type ConsumerChain struct {
	// Name is how a reason names the chain.
	Name    string
	Extends []string
}

// structureChain is what a Structure project stands on, the sets settings_file's Structure recognition gives.
var structureChain = ConsumerChain{
	Name:    "the Structure chain",
	Extends: []string{"cohere:react", "cohere:next", "cohere:tailwind", "cohere:system-inc/structure"},
}

// baseChain is what a Base project with React stands on, the sets settings_file's nexus recognition gives.
var baseChain = ConsumerChain{
	Name:    "the Base chain",
	Extends: []string{"cohere:react", "cohere:system-inc/base"},
}

// Mapping is one repository whose tsconfig maps a library into its tree, and the file that maps it, from the
// repository's root.
type Mapping struct {
	Repository string
	File       string
}

// Consumer is one chain that judges a library's code, and every repository that judges it through that chain.
type Consumer struct {
	Chain    ConsumerChain
	Mappings []Mapping
}

// Libraries are the library sets, in the order they are written.
var Libraries = []Library{
	{
		SetFile:            "system-inc/nexus.json",
		Name:               "Nexus",
		RepresentativeFile: "source/capabilities/Capability.ts",
		Consumers: []Consumer{
			{Chain: structureChain, Mappings: []Mapping{
				// "@nexus/*": ["../../libraries/structure/libraries/nexus/*"]
				{Repository: "www-phi-health", File: "libraries/structure/TypeScript.jsonc"},
				// The same line, in the Structure ahra vendors.
				{Repository: "ahra", File: "libraries/structure/TypeScript.jsonc"},
				// "@nexus/*": ["./libraries/structure/libraries/nexus/*"]
				{Repository: "connected", File: "www-connected-app-cohere-zero/tsconfig.json"},
			}},
			{Chain: baseChain, Mappings: []Mapping{
				// "@nexus/*": ["../../libraries/base/libraries/nexus/*"]
				{Repository: "api-phi-health", File: "libraries/base/TypeScript.jsonc"},
			}},
		},
	},
	{
		SetFile:            "system-inc/nexus-project.json",
		Name:               "Phi's nexus-project",
		RepresentativeFile: "source/PhiIdentity.ts",
		Consumers: []Consumer{
			// ahra vendors no nexus-project, so it is no consumer of this one.
			{Chain: structureChain, Mappings: []Mapping{
				// "@nexus-project/*": ["../../libraries/nexus-project/*"]
				{Repository: "www-phi-health", File: "libraries/structure/TypeScript.jsonc"},
				// "@nexus-project/*": ["./libraries/nexus-project/*"]
				{Repository: "connected", File: "www-connected-app-cohere-zero/tsconfig.json"},
			}},
			{Chain: baseChain, Mappings: []Mapping{
				// "@nexus-project/*": ["../../libraries/nexus-project/*"]
				{Repository: "api-phi-health", File: "libraries/base/TypeScript.jsonc"},
			}},
		},
	},
	{
		SetFile:            "system-inc/base-library.json",
		Name:               "Base",
		RepresentativeFile: "source/foundation/module/BaseModule.ts",
		// api-phi-health's libraries/base/Cohere.ts, which says Base's departures and the folders the time redo has
		// cleared (#c8hbhd2).
		OwnSettingsFile: "Cohere.ts",
		Consumers: []Consumer{
			{Chain: baseChain, Mappings: []Mapping{
				// "@base/*": ["../../libraries/base/*"]
				{Repository: "api-phi-health", File: "libraries/base/TypeScript.jsonc"},
			}},
		},
	},
	{
		SetFile:            "system-inc/structure-library.json",
		Name:               "Structure",
		RepresentativeFile: "source/services/network/NetworkService.ts",
		Consumers: []Consumer{
			{Chain: structureChain, Mappings: []Mapping{
				// "@structure/*": ["../../libraries/structure/*"]
				{Repository: "ahra", File: "libraries/structure/TypeScript.jsonc"},
				// The same line, in the Structure www-phi-health vendors.
				{Repository: "www-phi-health", File: "libraries/structure/TypeScript.jsonc"},
				// "@structure/*": ["./libraries/structure/*"]
				{Repository: "connected", File: "www-connected-app-cohere-zero/tsconfig.json"},
			}},
		},
	},
}

// librarySetBase is what every library set extends: the set every consumer chain already stands on, so a
// library set writes only where the union departs from them.
const librarySetBase = "cohere:typescript"

// projectImportRule is put in every library set at error, and the consumer chains' own setting of it is left out
// of the union. A consumer names the library it guards by a libraryDirectory, the folder it vendors the library at,
// which means nothing from the library's own root, so a library set names none: the rule's bare form, which judges
// every file as the library's (#g1rnk3t). What the library may import from @project/ is its contract with the
// project that vendors it, declared per library in ProjectImportAllowances rather than ranked, and a library with
// no row there may import nothing from @project/ at all.
const projectImportRule = "nexus/boundary-no-project-import"

// RankingKind is how a ranking row orders a rule's options.
type RankingKind string

// RankingAllowance reads each named key of the rule's one option object as an allowance: a list of what the rule
// leaves alone, or a boolean that leaves something alone when true. Granting less is stricter, so the strictest
// value is what every chain grants: the lists' intersection, a boolean true only where every chain sets it true,
// and a key absent from any chain absent. Absent is the strictest only where the rule grants nothing for a key it
// is not given, so the row says so of each key (KeyAbsence), and a key it does not call strict fails the generator.
const RankingAllowance RankingKind = "Allowance"

// RankingChainsAgreement keeps the one form the row names, AgreedOption, over cohere:typescript's, where every
// chain that turns the rule on gives exactly that form. It is for an allowance cohere:typescript refuses and every
// consumer grants for a reason the row states, which the departure it writes repeats. Chains that give anything
// else, from one another or from AgreedOption, are ranked as RankingAllowance ranks them, cohere:typescript's form
// among the inputs, so the row never keeps more than it names.
const RankingChainsAgreement RankingKind = "ChainsAgreement"

// RankingRestriction reads each option element as one thing the rule restricts. Restricting more is stricter, so
// the strictest value is every element any input names, once each.
const RankingRestriction RankingKind = "Restriction"

// RankingTypeScriptSetForm says the consumer chains, agreeing among themselves, set the rule's options only looser
// than cohere:typescript's form, so cohere:typescript's form is the stricter and is kept. Chains that disagree with
// one another are not ranked by it.
const RankingTypeScriptSetForm RankingKind = "TypeScriptSetForm"

// KeyAbsence is what a rule does with an allowance key its options leave out, as the rule's own decoder and run read
// it.
type KeyAbsence string

// KeyAbsenceStrict is a key whose absence grants nothing: an empty list, a false boolean. Intersecting such a key
// drops it where one chain leaves it out, and dropping it is the strictest reading.
const KeyAbsenceStrict KeyAbsence = "Strict"

// KeyAbsencePermissive is a key whose absence grants something by the rule's own default. Dropping it where one
// chain leaves it out would grant that default, more than the chains that set it give, so the generator refuses
// to intersect it.
const KeyAbsencePermissive KeyAbsence = "Permissive"

// Ranking is how one rule's options rank, so chains that set them differently resolve to the stricter.
type Ranking struct {
	Kind RankingKind
	// Keys are the allowance keys RankingAllowance intersects, each with what the rule does when it is absent.
	Keys map[string]KeyAbsence
	// AgreedOption is the one option element, as JSON, a RankingChainsAgreement row keeps.
	AgreedOption string
	// Reason is why a RankingChainsAgreement row keeps a form looser than cohere:typescript's, which the departure
	// it writes says.
	Reason string
}

// Rankings are the rules whose options the consumer chains and cohere:typescript set differently, each with how its
// options rank. A disagreement on a rule with no row here, or on a key its row does not name, fails the generator by
// name: an option is never picked between them on a guess. Each allowance key's absence is as the rule's options
// code reads it, named beside the key.
var Rankings = map[string]Ranking{
	// Structure and Base allow @ts-expect-error with a description, and @ts-check, where cohere:adamic bans all four.
	"@typescript-eslint/ban-ts-comment": {Kind: RankingTypeScriptSetForm},
	// Structure and Base allow an interface that extends one type and adds nothing, which cohere:typescript bans.
	"@typescript-eslint/no-empty-object-type": {Kind: RankingTypeScriptSetForm},
	// Structure and Base allow the escape and bell bytes written as escapes, where cohere:typescript allows no
	// control character.
	"no-control-regex": {
		Kind: RankingChainsAgreement,
		// NoControlRegexOptions.AllowedEscapes absent is an empty list, which allows no escape.
		Keys:         map[string]KeyAbsence{"allowedEscapes": KeyAbsenceStrict},
		AgreedOption: `{"allowedEscapes": ["\u001b", "\u0007"]}`,
		Reason: "terminal parsing matches those two bytes, ESC and BEL, and spelling them through " +
			"`String.fromCharCode` would only hide them.",
	},
	// Structure and Base add Buffer to the globals cohere:typescript restricts.
	"no-restricted-globals": {Kind: RankingRestriction},
	// Base lets a decorated class stand empty, since a decorated class is a registration.
	"@typescript-eslint/no-extraneous-class": {
		Kind: RankingAllowance,
		// DefaultNoExtraneousClassSettings leaves AllowWithDecorator false.
		Keys: map[string]KeyAbsence{"allowWithDecorator": KeyAbsenceStrict},
	},
	// Base lets overloads differ only by their parameters' names.
	"@typescript-eslint/unified-signatures": {
		Kind: RankingAllowance,
		// UnifiedSignaturesOptions defaults both fields to false, Go's zero value.
		Keys: map[string]KeyAbsence{"ignoreDifferentlyNamedParameters": KeyAbsenceStrict},
	},
	// Structure leaves React's propTypes and displayName, Base those and drizzle's shouldOmitSQLParens.
	"adamic/no-optional-widening": {
		Kind: RankingAllowance,
		// An empty UncheckedMembers leaves no missing member unchecked.
		Keys: map[string]KeyAbsence{"uncheckedMembers": KeyAbsenceStrict},
	},
	// Structure proves React's useCallback.
	"adamic/no-void-widening": {
		Kind: RankingAllowance,
		// An empty CallbackOrigins proves no call's result.
		Keys: map[string]KeyAbsence{"callbackOrigins": KeyAbsenceStrict},
	},
	// Base leaves drizzle's column builders.
	"adamic/nominal-class": {
		Kind: RankingAllowance,
		// An empty UncheckedCalls leaves no call unjudged.
		Keys: map[string]KeyAbsence{"uncheckedCalls": KeyAbsenceStrict},
	},
	// Structure names Next's mandated spellings. Each list empty matches no file and no scope, so every identifier
	// is judged on its merits.
	"nexus/consistency-no-abbreviated-identifier": {Kind: RankingAllowance, Keys: map[string]KeyAbsence{
		"frameworkParameterFilePatterns":  KeyAbsenceStrict,
		"frameworkConstantFilePatterns":   KeyAbsenceStrict,
		"frameworkParameterScopeNames":    KeyAbsenceStrict,
		"frameworkParameterScopeSuffixes": KeyAbsenceStrict,
	}},
	// Structure names Next's and graphql-codegen's exported constants.
	"nexus/consistency-require-constant-casing": {
		Kind: RankingAllowance,
		// An empty FrameworkConstantNames exempts no constant.
		Keys: map[string]KeyAbsence{"frameworkConstantNames": KeyAbsenceStrict},
	},
	// Structure names the variables its build inlines.
	"nexus/correctness-require-environment-variable": {
		Kind: RankingAllowance,
		// An empty BuildInlinedEnvironmentVariables names no variable the build inlines.
		Keys: map[string]KeyAbsence{"buildInlinedEnvironmentVariables": KeyAbsenceStrict},
	},
}

// ConsumerLocation is an option key that names where a module lives in a consumer's own tree, so it describes the
// consumer and never the library: a library judged from its own root reaches no such module. A library set drops
// the key, and the rule, given none, skips each file and says so on the run's coverage, which is the honest reading
// where the module isn't there. The one exception is the library whose own module the key names, which reaches it
// from its own root as its consumers do, so the key describes that library: KeptBy names each such library's set,
// and that set keeps the key.
type ConsumerLocation struct {
	Rule   string
	Key    string
	Reason string
	// KeptBy are the library sets, by `extends` name, whose own module the key names, each keeping it.
	KeptBy []string
	// KeptReason is why each set in KeptBy keeps the key.
	KeptReason string
}

// ConsumerLocations are the keys the library sets drop from the union's options.
var ConsumerLocations = []ConsumerLocation{
	{
		Rule: "structure/network-no-direct-fetch",
		Key:  "networkServiceModule",
		Reason: "cohere:system-inc/structure names Structure's NetworkService, which a page sends its requests " +
			"through, and a library below Structure can't import it, so fetch is the transport there (#1247).",
		KeptBy: []string{"cohere:system-inc/structure-library"},
		KeptReason: "the module is Structure's own NetworkService, which Structure's code imports through " +
			"@structure as a page does, so a fetch anywhere else in Structure is the call the rule points to " +
			"NetworkService. Dropped, the rule would skip every file of Structure's.",
	},
}

// ProjectImportAllowance is a library set that takes the `allowed` list of projectImportRule from one consumer set,
// the set that states the library's contract with the project vendoring it: the `@project/` specifiers the
// library's own code imports because the project answers what the library asks. The set writes the rule as
// `["error", {"allowed": [...]}]`, the source set's list exactly, and no libraryDirectory.
type ProjectImportAllowance struct {
	// Library is the library set, by `extends` name, and Source the consumer set whose `allowed` it takes.
	Library string
	Source  string
	Reason  string
}

// ProjectImportAllowances are the library sets whose code may import from @project/, each with the set its list is
// taken from. Nexus and Phi's nexus-project have no row, so the rule stays bare in their sets and allows nothing.
var ProjectImportAllowances = []ProjectImportAllowance{
	{
		Library: "cohere:system-inc/structure-library",
		Source:  "cohere:system-inc/structure",
		Reason: "Structure reads its project's Project, theme names, ops pages, package.json and theme stylesheet " +
			"through @project/, the files a Structure project keeps for Structure to read.",
	},
	{
		Library: "cohere:system-inc/base-library",
		Source:  "cohere:system-inc/base",
		Reason:  "Base reads its project's Project through @project/, as every Base project keeps it.",
	},
}

// SettingOverride is one key of a settings namespace a library set writes over the block its consumer chains share,
// declared here because the chains' value names a file in a consumer's own tree, which the library's own root does
// not hold, and the library keeps the same file at a place of its own. The rest of the namespace stays as the
// chains share it.
type SettingOverride struct {
	// Library is the library set, by `extends` name.
	Library   string
	Namespace string
	Key       string
	// Value is the key's value, as JSON.
	Value  string
	Reason string
}

// SettingOverrides are the declared settings keys the library sets write over their chains' shared blocks.
var SettingOverrides = []SettingOverride{
	{
		Library:   "cohere:system-inc/structure-library",
		Namespace: "better-tailwindcss",
		Key:       "entryPoint",
		Value:     `"./source/theme/styles/global.css"`,
		Reason: "cohere:system-inc/structure names a project's theme at ./source/theme/styles/theme.css or " +
			"./app/_theme/styles/theme.css, neither of which Structure's own root holds. That theme imports " +
			"Structure's own stylesheet, " +
			"source/theme/styles/global.css, which imports tailwindcss and Structure's variables, utilities and " +
			"animations, so the Tailwind rules read Structure's classes there.",
	},
}

// Exception is a rule setting every library set gives a group of its files over the union, declared here because it
// is narrower than anything a consumer chain gives, so no ranking could reach it. The set writes it as an override
// at error with Options as the one option element, after every override the chains share, so it is the last word
// for those files.
type Exception struct {
	Rule    string
	Files   []string
	Options string
	Reason  string
}

// testFilePatterns are every test file by test_material.IsTestFile's notion, a `.Test` name before each script
// extension it names and Adamic's `.a`, as cohere:system-inc/base's test override names them, and every file under a
// `tests` folder, where nexus/consistency-require-test-material-in-tests-folder keeps what tests read: a folder of
// that exact name at any depth.
var testFilePatterns = []string{
	"**/*.Test.ts",
	"**/*.Test.tsx",
	"**/*.Test.js",
	"**/*.Test.jsx",
	"**/*.Test.mts",
	"**/*.Test.cts",
	"**/*.Test.a",
	"**/tests/**",
}

// Exceptions are the declared exceptions every library set writes, in order.
var Exceptions = []Exception{
	{
		Rule:    "@typescript-eslint/ban-ts-comment",
		Files:   testFilePatterns,
		Options: `{"ts-expect-error": "allow-with-description", "ts-ignore": true, "ts-nocheck": true, "ts-check": true}`,
		Reason: "A test may write `@ts-expect-error` with a description: a test that a call does not compile has no " +
			"other spelling, and the description says what must not compile. `@ts-ignore` and `@ts-nocheck` stay " +
			"refused here too, as does `@ts-check`, as everywhere in the library (" + ticket + ").",
	},
}

// Off is a rule some library sets turn off over the union, declared here because the consumer chains turn it on and
// the library's own code does not hold to it yet. A library keeps no settings file, so the debt a consumer says in its
// own Cohere.ts is said here. The set writes the rule off with Reason under `reasons`, or under `departures` where
// cohere:typescript writes the rule, so a run over the library reads why beside the off.
type Off struct {
	Rule string
	// Libraries are the library sets, by `extends` name, that turn the rule off.
	Libraries []string
	Reason    string
}

// librariesWithoutSettingsFile is every library set by `extends` name whose library keeps no settings file of its own,
// for an Off every such library holds. A library that keeps one says the same debt in it (Library.OwnSettingsFile).
var librariesWithoutSettingsFile = librarySetNamesWithoutSettingsFile(Libraries)

// sharedLibrarySets are the sets of the libraries every product's projects share, Nexus, Base and Structure, by
// `extends` name: every library set but Phi's own nexus-project.
var sharedLibrarySets = []string{
	"cohere:system-inc/nexus",
	"cohere:system-inc/base-library",
	"cohere:system-inc/structure-library",
}

// librarySetNamesWithoutSettingsFile are the sets, by `extends` name and in order, of the libraries that keep no
// settings file of their own.
func librarySetNamesWithoutSettingsFile(libraries []Library) []string {
	names := make([]string, 0, len(libraries))
	for _, library := range libraries {
		if library.OwnSettingsFile == "" {
			names = append(names, library.SetName())
		}
	}
	return names
}

// libraryDebt closes the reason of each Off the time redo lifts.
const libraryDebt = " #qj05hn2 turns it on here once the library reads 0. The library keeps no settings file, so the " +
	"debt is said here; consumers, and Base in its own Cohere.ts, have it on and say their own debt there."

// Offs are the rules the library sets turn off over the union, each with why, in order.
var Offs = []Off{
	{
		Rule:      "nexus/correctness-no-date",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until the time redo (#7hzpn92) moves this library's Date reads behind " +
			"Instant.fromDate and Instant.toDate, in the wave that holds Date to those two edges (#0wkgsae)." +
			libraryDebt,
	},
	{
		Rule:      "nexus/correctness-no-instant-operator",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until the time redo (#7hzpn92) moves this library's comparisons of two " +
			"instants onto Instant's members, in the wave that makes InstantType nanoseconds (#0wkgsae)." + libraryDebt,
	},
	{
		Rule:      "nexus/correctness-no-unitless-instant-number",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until the time redo (#7hzpn92) moves this library's instant numbers onto " +
			"Instant's unit-named members, in the wave that makes InstantType nanoseconds (#0wkgsae)." + libraryDebt,
	},
	{
		Rule:      "nexus/correctness-no-load-time-work",
		Libraries: []string{"cohere:system-inc/nexus", "cohere:system-inc/structure-library"},
		Reason: "Off in Nexus's and Structure's sets until phi's wave (#kxbck69) takes each library's statements " +
			"that do work at its top level to 0: phi's Nexus holds one, in the test reporter node loads by " +
			"`--test-reporter`, whose default export makes it no script, and the copies ahra vendors still hold " +
			"work in modules. #jhcxsc3 turns it on here once the library reads 0. The library keeps no settings " +
			"file, so the debt is said here; Phi's nexus-project reads 0 and has it on.",
	},
	{
		Rule:      "nexus/consistency-require-boolean-name",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until phi's boolean waves (#pwsp8vy) take each library's state booleans to " +
			"questions with is, has or can, its options to plain names, and its should, did and was to 0. #pwsp8vy " +
			"turns it on here once the library reads 0. The library keeps no settings file, so the debt is said " +
			"here; consumers have it on and say their own debt in their Cohere.ts.",
	},
	{
		Rule:      "nexus/consistency-require-time-unit",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until the time-unit wave (#ne3h3z8) takes each library's numbers named as " +
			"a time to Durations and Instants, or to names that say their unit, and its positions named At to index " +
			"or position. #ne3h3z8 turns it on here once the library reads 0. The library keeps no settings file, so " +
			"the debt is said here; consumers have it on and say their own debt in their Cohere.ts.",
	},
	{
		Rule:      "nexus/consistency-require-schema-field-by-reference",
		Libraries: librariesWithoutSettingsFile,
		Reason: "Off in the library sets until phi's field waves (#m38k0rn) take each library's inputs, outputs and " +
			"forms to fields taken by reference from their entity or a named home. #m38k0rn turns it on here once " +
			"the library reads 0. The library keeps no settings file, so the debt is said here; consumers have it " +
			"on and say their own debt in their Cohere.ts.",
	},
	{
		Rule:      "nexus/correctness-no-raw-json",
		Libraries: []string{"cohere:system-inc/nexus", "cohere:system-inc/structure-library"},
		Reason: "Off in Nexus's and Structure's sets until phi's serialize waves (#9keatdg) move each library's raw " +
			"`JSON.stringify` and `JSON.parse` onto Nexus's Json: each copy of Nexus holds 34 in its source and 96 " +
			"in its tests, and Structure 1 in its source and 4 in its tests. #9keatdg turns it on here once the " +
			"library reads 0. The library keeps no settings file, so the debt is said here; Phi's nexus-project " +
			"reads 0 and has it on, and Base says its own debt in its Cohere.ts.",
	},
	{
		Rule:      "nexus/correctness-require-schema-serialization",
		Libraries: []string{"cohere:system-inc/nexus", "cohere:system-inc/structure-library"},
		Reason: "Off in Nexus's and Structure's sets until each library's crossings between a schema and JSON text " +
			"are written with the schema's own `serialize` and `deserialize` (#schtxt1): Nexus holds 5 in its source " +
			"and 12 in its tests, and Structure 1 in its source and 1 in its tests. #schtxt1 turns it on here once " +
			"the library reads 0. Phi's nexus-project reads 0 and has it on, and Base holds 3 in its tests, which " +
			"are its own Cohere.ts's to say.",
	},
}

// On is a rule some library sets turn on at error over the union, declared here because it holds the library's own
// code to a rule no consumer chain turns on: a promise the library makes to every project that vendors it, which a
// consumer's chain is not asked to keep. A set loads its rules with no reason beside an on, so Reason is said here.
type On struct {
	Rule string
	// Libraries are the library sets, by `extends` name, that turn the rule on.
	Libraries []string
	Reason    string
}

// Ons are the rules the library sets turn on over the union, each with why, in order.
var Ons = []On{
	{
		Rule:      "nexus/boundary-no-product-name",
		Libraries: sharedLibrarySets,
		Reason: "Nexus, Base and Structure are shared by the projects of Phi, Connected, ahra and Loom, so none " +
			"names a product: an example takes a neutral name and what a product owns lives in its own project " +
			"(Kirk, #1ddjmw7; #4de1x11). It holds the libraries' own code, and no consumer set carries it, so a " +
			"product's own project names it freely. nexus-project is Phi's own library, shared between Phi's api " +
			"and www, so its set leaves the rule out.",
	},
	{
		Rule: "nexus/correctness-no-load-time-work",
		Libraries: []string{
			"cohere:system-inc/nexus",
			"cohere:system-inc/nexus-project",
			"cohere:system-inc/structure-library",
		},
		Reason: "A Nexus or Structure module does nothing when it loads: its top level declares and runs no " +
			"statement, so importing one for a single function starts nothing else (Kirk, #kxbck69). It holds the " +
			"libraries' own code, and no consumer chain is asked to hold its own yet.",
	},
}

// LibraryOption is a rule's options one library set gives every file of its library over the union, declared here
// because they are the library's own idiom by a standing ruling, not a consumer's looseness, so the ranking that takes
// the stricter side against cohere:typescript must not reach them. The set writes the rule at error with Options as
// its one option element, and says Reason as the departure.
type LibraryOption struct {
	// Library is the library set, by `extends` name.
	Library string
	Rule    string
	Options string
	Reason  string
}

// LibraryOptions are the options library sets give their rules over the union, in order.
var LibraryOptions = []LibraryOption{
	{
		Library: "cohere:system-inc/base-library",
		Rule:    "@typescript-eslint/no-extraneous-class",
		Options: `{"allowWithDecorator": true}`,
		Reason: "A decorated class is a registration, not a namespace: a DI token, an RPC or GraphQL service, or a " +
			"test's fixture standing for one is empty by design, which is Base's own idiom as " +
			"cohere:system-inc/base rules it (@system_cohere in 17199, api b9d02dbc). It holds in Base's source as " +
			"in its tests, and an empty class with no decorator still reports (#hg6gdkz).",
	},
}
