package documentation_data

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	golanguagerule "github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// Rules is rules.json: one row per registered rule, and a note per field saying where it comes from.
type Rules struct {
	SourceNotes map[string]string `json:"sourceNotes"`
	Count       int               `json:"count"`
	Rules       []RuleRow         `json:"rules"`
}

// RuleRow is one registered rule.
type RuleRow struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	// Namespace is the part of the name before its last slash, empty for an ESLint core rule or one of
	// our own rules registered bare.
	Namespace string `json:"namespace,omitempty"`
	Origin    string `json:"origin"`
	// UpstreamName is the rule's name in the plugin it was ported from, for a port. A rule registers
	// under its real upstream spelling, so for a port it is the registered name.
	UpstreamName string `json:"upstreamName,omitempty"`
	// Aliases are the other names a disable directive may call a TypeScript rule by, the twin a plugin of ours runs
	// in its place under ESLint, as its registration declares them.
	Aliases []string `json:"aliases,omitempty"`
	// Category is our own rule's category from the naming scheme (policy/RuleNaming.json). A port has
	// none: its name is its upstream's, and the scheme does not judge it.
	Category  string       `json:"category,omitempty"`
	TypeAware bool         `json:"typeAware"`
	Options   *RuleOptions `json:"options,omitempty"`
	// MessageIds and FixKind are what the rule's own tests assert, read from its examples. A rule whose
	// tests assert no fix has no FixKind rather than "none": a fix no test shows is not a fix absent.
	MessageIds []string          `json:"messageIds,omitempty"`
	FixKind    string            `json:"fixKind,omitempty"`
	Sets       []RuleSetSeverity `json:"sets,omitempty"`
	Swift      *SwiftVerdict     `json:"swift,omitempty"`
	// TypeScriptRules is, for a Swift rule, every TypeScript rule of our own the Swift verdict catalog says it
	// carries. Empty for a Swift rule no verdict names.
	TypeScriptRules []string `json:"typeScriptRules,omitempty"`
}

// RuleOptions is what a rule's registration declares about its options.
type RuleOptions struct {
	// Elements is "one" for a rule decoding a single option element, "many" for one decoding upstream's
	// whole option list.
	Elements string `json:"elements"`
	// AnchorsPaths is a rule whose options name places on disk, resolved against the settings file.
	AnchorsPaths bool `json:"anchorsPaths,omitempty"`
	// Required is a rule that checks nothing without its options, so cohere refuses it bare.
	Required bool `json:"required,omitempty"`
}

// RuleSetSeverity is one carried set that turns the rule on, at the severity it resolves to.
type RuleSetSeverity struct {
	Set      string `json:"set"`
	Severity string `json:"severity"`
}

// SwiftVerdict is the Swift catalog's ruling on a TypeScript rule.
type SwiftVerdict struct {
	Verdict   string `json:"verdict"`
	SwiftRule string `json:"swiftRule,omitempty"`
}

var ruleSourceNotes = map[string]string{
	"name": "the rule registry (internal/typescript_language/registry), as `cohere --rules` lists it",
	"language": "the registry the row comes from: the TypeScript linter's (internal/typescript_language/registry), " +
		"cohere-go's (internal/go_language/rules), swift_language/Rules.json for Swift",
	"namespace": "the registered name, before its last slash",
	"origin": "for TypeScript, the registered namespace, and for a bare name the Go package that registers it; " +
		"for Swift, the origin each rule declares (swift_language/Rules.json); " +
		"for Go, the origin each rule declares (internal/go_language/rules)",
	"upstreamName": "for TypeScript, the registered name, for a rule ported from a plugin or ESLint core; " +
		"for Swift, the id a ported rule declares (swift_language/Rules.json); " +
		"for Go, the analyzer or check a ported rule names (internal/go_language/rules)",
	"aliases": "for TypeScript, the Aliases the rule's registration declares: the other names a disable " +
		"directive may call it by",
	"category": "the name of one of our own rules, split by the naming scheme's closed lists (policy/RuleNaming.json)",
	"typeAware": "the rule's NeedsTypeChecker declaration, or for Swift the typeAware " +
		"swift_language/Rules.json declares, or for Go the TypeAware its registration declares",
	"options":    "the rule's registration: which decoder it carries and whether it requires options",
	"messageIds": "the message ids the rule's own tests assert (examples/<rule>.json)",
	"fixKind": "whether the rule's own tests show a fix, a suggestion, or both (examples/<rule>.json); for Go, " +
		"\"fix\" when a run without --no-fix fixes the rule's findings (internal/go_language's FixingRules)",
	"sets": "each carried rule set as the loader resolves it, at warn or error, top-level rules only; a generated " +
		"set (internal/settings/library_sets) is left out, since its rules are its consumers'",
	"swift": "internal/documentation_data/SwiftPortVerdicts.json",
	"typeScriptRules": "internal/documentation_data/SwiftPortVerdicts.json, read from the Swift side: the " +
		"TypeScript rules whose verdict names this rule",
}

// ownOrigin is the origin of a rule this organization wrote rather than ported.
const ownOrigin = "own"

// swiftOrigins are the origins a Swift rule may declare. One outside them refuses the build, so a new
// upstream tool cannot publish without being named here.
var swiftOrigins = map[string]bool{ownOrigin: true, "swiftlint": true, "swift-format": true}

// swiftNamespace is the namespace every Swift rule registers under.
const swiftNamespace = "cohere-swift"

// namespaceOrigins names where each registered namespace's rules come from. A namespace missing here
// fails the build, so a new plugin's rules cannot publish with no origin.
var namespaceOrigins = map[string]string{
	"@typescript-eslint":                "typescript-eslint",
	"react":                             "react",
	"react-hooks":                       "react-hooks",
	"@next/next":                        "next",
	"better-tailwindcss":                "tailwind",
	"boundaries":                        "boundaries",
	"@eslint-community/eslint-comments": "eslint-comments",
	"base":                              "own",
	"structure":                         "own",
	"nexus":                             "own",
	"adamic":                            "own",
}

// corePackage is the Go package ESLint core's ports register from. A bare name registered anywhere else
// is one of our own rules.
const corePackage = "github.com/system-inc/cohere/internal/typescript_language/rules/core"

// buildRules renders one row per registration, in name order.
func buildRules(inputs Inputs, sets []RuleSet) (Rules, error) {
	verdicts, swiftVerdictsError := swiftVerdicts(inputs.SwiftVerdicts)
	if swiftVerdictsError != nil {
		return Rules{}, swiftVerdictsError
	}
	enabledBy := map[string][]RuleSetSeverity{}
	for _, set := range sets {
		// A generated set is its consumers' rules again, so naming it beside them would only say the same twice.
		if set.Generated != nil {
			continue
		}
		for name, severity := range listedRules(set.Rules) {
			if severity == settings.SeverityOff {
				continue
			}
			enabledBy[name] = append(enabledBy[name], RuleSetSeverity{Set: set.Name, Severity: severity.String()})
		}
	}

	rows := make([]RuleRow, 0, len(inputs.Registrations))
	for _, registration := range inputs.Registrations {
		name := registration.Name
		row := RuleRow{
			Name:      name,
			Language:  "TypeScript",
			Aliases:   registration.Aliases,
			TypeAware: registration.NeedsTypeChecker,
			Sets:      enabledBy[name],
		}
		if slash := strings.LastIndex(name, "/"); slash >= 0 {
			row.Namespace = name[:slash]
		}
		origin, originOfError := originOf(row.Namespace, registration.RunPackage)
		if originOfError != nil {
			return Rules{}, fmt.Errorf("documentation_data: %s: %w", name, originOfError)
		}
		row.Origin = origin
		if origin != ownOrigin {
			row.UpstreamName = name
		} else {
			// One of our own rules whose name does not fit the scheme refuses the build, so it cannot publish.
			parsed, parseRuleNameError := policy.Naming.ParseRuleName(
				row.Namespace,
				name[strings.LastIndex(name, "/")+1:],
			)
			if parseRuleNameError != nil {
				return Rules{}, fmt.Errorf("documentation_data: %s: %w", name, parseRuleNameError)
			}
			row.Category = parsed.Category
		}
		row.Options = optionsOf(registration)
		if examples, present := inputs.Examples[name]; present {
			row.MessageIds = examples.MessageIds()
			row.FixKind = examples.FixKind()
		}
		if verdict, present := verdicts[name]; present {
			row.Swift = &verdict
		}
		rows = append(rows, row)
	}
	swiftRows, buildSwiftRowsError := buildSwiftRows(inputs.SwiftRules, verdicts)
	if buildSwiftRowsError != nil {
		return Rules{}, buildSwiftRowsError
	}
	rows = append(rows, swiftRows...)
	goRows, buildGoRowsError := buildGoRows(inputs.GoRules, inputs.GoFixingRules)
	if buildGoRowsError != nil {
		return Rules{}, buildGoRowsError
	}
	rows = append(rows, goRows...)
	sort.Slice(rows, func(left, right int) bool { return rows[left].Name < rows[right].Name })
	return Rules{SourceNotes: ruleSourceNotes, Count: len(rows), Rules: rows}, nil
}

// buildSwiftRows renders one row per Swift rule. A row naming no known origin, one of our own rules
// outside the naming scheme, and a verdict naming a Swift rule the registry does not hold each refuse the build.
func buildSwiftRows(registry []byte, verdicts map[string]SwiftVerdict) ([]RuleRow, error) {
	var entries []struct {
		Name         string `json:"name"`
		Origin       string `json:"origin"`
		UpstreamName string `json:"upstreamName"`
		TypeAware    bool   `json:"typeAware"`
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(registry, &entries); unmarshalOptionsError != nil {
		return nil, fmt.Errorf("documentation_data: reading swift_language/Rules.json: %w", unmarshalOptionsError)
	}
	carries := map[string][]string{}
	for typeScriptRule, verdict := range verdicts {
		if verdict.SwiftRule != "" {
			carries[verdict.SwiftRule] = append(carries[verdict.SwiftRule], typeScriptRule)
		}
	}

	rows := make([]RuleRow, 0, len(entries))
	for _, entry := range entries {
		leaf, found := strings.CutPrefix(entry.Name, swiftNamespace+"/")
		if !found {
			return nil, fmt.Errorf("documentation_data: the Swift rule %s is not under %s/", entry.Name, swiftNamespace)
		}
		if !swiftOrigins[entry.Origin] {
			return nil, fmt.Errorf(
				"documentation_data: %s: the origin %q is not one of own, swiftlint, swift-format",
				entry.Name,
				entry.Origin,
			)
		}
		row := RuleRow{
			Name:         entry.Name,
			Language:     "Swift",
			Namespace:    swiftNamespace,
			Origin:       entry.Origin,
			UpstreamName: entry.UpstreamName,
			TypeAware:    entry.TypeAware,
		}
		if entry.Origin == ownOrigin {
			parsed, parseRuleNameError := policy.Naming.ParseRuleName(swiftNamespace, leaf)
			if parseRuleNameError != nil {
				return nil, fmt.Errorf("documentation_data: %s: %w", entry.Name, parseRuleNameError)
			}
			row.Category = parsed.Category
		}
		row.TypeScriptRules = carries[entry.Name]
		sort.Strings(row.TypeScriptRules)
		delete(carries, entry.Name)
		rows = append(rows, row)
	}
	if len(carries) > 0 {
		dangling := make([]string, 0, len(carries))
		for swiftRule := range carries {
			dangling = append(dangling, swiftRule)
		}
		sort.Strings(dangling)
		return nil, fmt.Errorf(
			"documentation_data: the Swift verdicts name %v, which swift_language/Rules.json does not hold",
			dangling,
		)
	}
	return rows, nil
}

// buildGoRows renders one row per cohere-go rule, with fixKind "fix" for each rule fixing names, the rules a run
// without --no-fix fixes. The registry's own Validate refuses a rule outside the namespace, with an origin it does
// not know, or with an upstream name its origin forbids or lacks, one of our own rules outside the naming scheme
// refuses the build here, as a TypeScript or Swift one does, and so does a fixing rule the registry does not hold, so
// the docs never claim a fix for a rule they do not list.
func buildGoRows(registered []golanguagerule.Rule, fixing []string) ([]RuleRow, error) {
	namespace := strings.TrimSuffix(golanguagerule.Namespace, "/")
	rows := make([]RuleRow, 0, len(registered))
	for _, goRule := range registered {
		if validateError := goRule.Validate(); validateError != nil {
			return nil, fmt.Errorf("documentation_data: %w", validateError)
		}
		row := RuleRow{
			Name:         goRule.Name,
			Language:     "Go",
			Namespace:    namespace,
			Origin:       string(goRule.Origin),
			UpstreamName: goRule.UpstreamName,
			TypeAware:    goRule.TypeAware,
		}
		if goRule.Origin == golanguagerule.OriginOwn {
			leaf := strings.TrimPrefix(goRule.Name, golanguagerule.Namespace)
			parsed, parseError := policy.Naming.ParseRuleName(namespace, leaf)
			if parseError != nil {
				return nil, fmt.Errorf("documentation_data: %s: %w", goRule.Name, parseError)
			}
			row.Category = parsed.Category
		}
		if slices.Contains(fixing, goRule.Name) {
			row.FixKind = "fix"
		}
		rows = append(rows, row)
	}
	for _, name := range fixing {
		if !slices.ContainsFunc(rows, func(row RuleRow) bool { return row.Name == name }) {
			return nil, fmt.Errorf(
				"documentation_data: %s is fixed by a run, and the Go registry holds no such rule",
				name,
			)
		}
	}
	return rows, nil
}

// originOf is where a rule comes from, by its namespace, or for a bare name by the package registering it.
func originOf(namespace string, packagePath string) (string, error) {
	if namespace == "" {
		if packagePath == corePackage {
			return "core", nil
		}
		return ownOrigin, nil
	}
	origin, known := namespaceOrigins[namespace]
	if !known {
		return "", fmt.Errorf("the namespace %q has no origin; add it to namespaceOrigins", namespace)
	}
	return origin, nil
}

// optionsOf reads what a registration declares about its options, or nil for a rule that takes none.
func optionsOf(registration rule.Entry) *RuleOptions {
	switch registration.Arity {
	case rule.OptionArityList:
		return &RuleOptions{Elements: "many", Required: registration.RequiresOptions}
	case rule.OptionArityAt:
		return &RuleOptions{Elements: "one", AnchorsPaths: true, Required: registration.RequiresOptions}
	case rule.OptionArityOne:
		return &RuleOptions{Elements: "one", Required: registration.RequiresOptions}
	case rule.OptionArityNone:
		// A rule that takes no options has no options row.
	}
	return nil
}

// swiftVerdicts reads the Swift catalog, keyed by TypeScript rule name.
func swiftVerdicts(catalog []byte) (map[string]SwiftVerdict, error) {
	var entries []struct {
		TypeScriptRule string  `json:"typeScriptRule"`
		Verdict        string  `json:"verdict"`
		SwiftRule      *string `json:"swiftRule"`
	}
	if decodeError := json.Unmarshal(catalog, &entries); decodeError != nil {
		return nil, fmt.Errorf("documentation_data: reading the Swift verdict catalog: %w", decodeError)
	}
	verdicts := make(map[string]SwiftVerdict, len(entries))
	for _, entry := range entries {
		verdict := SwiftVerdict{Verdict: entry.Verdict}
		if entry.SwiftRule != nil {
			verdict.SwiftRule = *entry.SwiftRule
		}
		verdicts[entry.TypeScriptRule] = verdict
	}
	return verdicts, nil
}
