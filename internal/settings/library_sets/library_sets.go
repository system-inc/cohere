// Package library_sets writes the house sets that judge our libraries from their own roots (#c8hbhd2):
// cohere:system-inc/nexus, cohere:system-inc/nexus-project and cohere:system-inc/base-library. Each is the strictest
// reading of what the repositories that vendor the library already hold its code to: the union of every rule any
// consumer chain turns on for the library's files, the stricter option kept where two chains disagree. Written by a
// generator from the consumer sets, never by hand, so a rule a consumer set turns on later cannot drift out of the
// library's set: the test beside this file recomputes them and fails until they are written again.
package library_sets

import (
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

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

// Library is one library set to write: the set's file under internal/settings/sets, the library's name as a reason
// says it, a file of the library's from its own root that every consumer chain is resolved on, and its consumers.
type Library struct {
	SetFile            string
	Name               string
	RepresentativeFile string
	Consumers          []Consumer
}

// SetName is the library set's name as `extends` names it: `cohere:system-inc/nexus`.
func (library Library) SetName() string {
	return settings_file.SetPrefix + strings.TrimSuffix(library.SetFile, ".json")
}

// Libraries are the three library sets, in the order they are written.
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
		Consumers: []Consumer{
			{Chain: baseChain, Mappings: []Mapping{
				// "@base/*": ["../../libraries/base/*"]
				{Repository: "api-phi-health", File: "libraries/base/TypeScript.jsonc"},
			}},
		},
	},
}

// librarySetBase is what every library set extends: the house sets every consumer chain already stands on, so a
// library set writes only where the union departs from them.
const librarySetBase = "cohere:typescript"

// projectImportRule is put in every library set at error with no options, and the consumer chains' own setting
// of it is left out of the union. A consumer names the library it guards by a libraryDirectory, the folder it
// vendors the library at, which means nothing from the library's own root; the rule is being taught that a
// recognized library's files may import nothing from @project/ at all (#g1rnk3t), the strictest reading, which
// needs no options. Until it is, the rule with no libraryDirectory declines every file.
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
// chain that turns the rule on gives exactly that form. It is for an allowance the house default refuses and every
// consumer grants for a reason the row states, which the departure it writes repeats. Chains that give anything
// else, from one another or from AgreedOption, are ranked as RankingAllowance ranks them, cohere:typescript's form
// among the inputs, so the row never keeps more than it names.
const RankingChainsAgreement RankingKind = "ChainsAgreement"

// RankingRestriction reads each option element as one thing the rule restricts. Restricting more is stricter, so
// the strictest value is every element any input names, once each.
const RankingRestriction RankingKind = "Restriction"

// RankingHouseDefault says the consumer chains, agreeing among themselves, set the rule's options only looser than
// cohere:typescript's form, so cohere:typescript's form is the stricter and is kept. Chains that disagree with one
// another are not ranked by it.
const RankingHouseDefault RankingKind = "HouseDefault"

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
	"@typescript-eslint/ban-ts-comment": {Kind: RankingHouseDefault},
	// Structure and Base allow an interface that extends one type and adds nothing, where the house allows none.
	"@typescript-eslint/no-empty-object-type": {Kind: RankingHouseDefault},
	// Structure and Base allow ESC and BEL written as escapes, where cohere:typescript allows no control character.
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
// consumer and never the library: a library judged from its own root reaches no such module. Every library set
// drops the key, and the rule, given none, skips each file and says so on the run's coverage, which is the honest
// reading where the module isn't there.
type ConsumerLocation struct {
	Rule   string
	Key    string
	Reason string
}

// ConsumerLocations are the keys every library set drops from the union's options.
var ConsumerLocations = []ConsumerLocation{
	{
		Rule: "structure/network-no-direct-fetch",
		Key:  "networkServiceModule",
		Reason: "cohere:system-inc/structure names Structure's NetworkService, which a page sends its requests " +
			"through, and a library below Structure can't import it, so fetch is the transport there (#1247).",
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

// testFilePatterns are every test file by source_name.IsTestFile's notion, a `.test` name before each script
// extension it names and Adamic's `.a`, as cohere:system-inc/base's test override names them, and every file under a
// `tests` folder, where nexus/consistency-require-test-material-in-tests-folder keeps what tests read: a folder of
// that exact name at any depth.
var testFilePatterns = []string{
	"**/*.test.ts",
	"**/*.test.tsx",
	"**/*.test.js",
	"**/*.test.jsx",
	"**/*.test.mts",
	"**/*.test.cts",
	"**/*.test.a",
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
