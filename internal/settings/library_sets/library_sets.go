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
// and a key absent from any chain absent.
const RankingAllowance RankingKind = "Allowance"

// RankingRestriction reads each option element as one thing the rule restricts. Restricting more is stricter, so
// the strictest value is every element any input names, once each.
const RankingRestriction RankingKind = "Restriction"

// RankingHouseDefault says the consumer chains, agreeing among themselves, set the rule's options only looser than
// cohere:typescript's form, so cohere:typescript's form is the stricter and is kept. Chains that disagree with one
// another are not ranked by it.
const RankingHouseDefault RankingKind = "HouseDefault"

// Ranking is how one rule's options rank, so chains that set them differently resolve to the stricter.
type Ranking struct {
	Kind RankingKind
	Keys []string
}

// Rankings are the rules whose options the consumer chains and cohere:typescript set differently, each with how its
// options rank. A disagreement on a rule with no row here, or on a key its row does not name, fails the generator by
// name: an option is never picked between them on a guess.
var Rankings = map[string]Ranking{
	// Structure and Base allow @ts-expect-error with a description, and @ts-check, where cohere:adamic bans all four.
	"@typescript-eslint/ban-ts-comment": {Kind: RankingHouseDefault},
	// Structure and Base allow an interface that extends one type and adds nothing, where the house allows none.
	"@typescript-eslint/no-empty-object-type": {Kind: RankingHouseDefault},
	// Structure and Base allow ESC and BEL written as escapes.
	"no-control-regex": {Kind: RankingAllowance, Keys: []string{"allowedEscapes"}},
	// Structure and Base add Buffer to the globals cohere:typescript restricts.
	"no-restricted-globals": {Kind: RankingRestriction},
	// Base lets a decorated class stand empty, since a decorated class is a registration.
	"@typescript-eslint/no-extraneous-class": {Kind: RankingAllowance, Keys: []string{"allowWithDecorator"}},
	// Base lets overloads differ only by their parameters' names.
	"@typescript-eslint/unified-signatures": {
		Kind: RankingAllowance,
		Keys: []string{"ignoreDifferentlyNamedParameters"},
	},
	// Structure leaves React's propTypes and displayName, Base those and drizzle's shouldOmitSQLParens.
	"adamic/no-optional-widening": {Kind: RankingAllowance, Keys: []string{"uncheckedMembers"}},
	// Structure proves React's useCallback.
	"adamic/no-void-widening": {Kind: RankingAllowance, Keys: []string{"callbackOrigins"}},
	// Base leaves drizzle's column builders.
	"adamic/nominal-class": {Kind: RankingAllowance, Keys: []string{"uncheckedCalls"}},
	// Structure names Next's mandated spellings.
	"nexus/consistency-no-abbreviated-identifier": {Kind: RankingAllowance, Keys: []string{
		"frameworkParameterFilePatterns",
		"frameworkConstantFilePatterns",
		"frameworkParameterScopeNames",
		"frameworkParameterScopeSuffixes",
	}},
	// Structure names Next's and graphql-codegen's exported constants.
	"nexus/consistency-require-constant-casing": {Kind: RankingAllowance, Keys: []string{"frameworkConstantNames"}},
	// Structure names the variables its build inlines.
	"nexus/correctness-require-environment-variable": {
		Kind: RankingAllowance,
		Keys: []string{"buildInlinedEnvironmentVariables"},
	},
}
