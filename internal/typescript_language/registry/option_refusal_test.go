package registry

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * Every registered decoder refuses an option key it does not declare, and names the key.
 *
 * option_decoding_test.go reads the source and proves every decode is strict. This one runs every
 * decoder and proves it behaves strictly, because a strict call can still be defeated: a decoder that
 * swallows the error and falls back to its defaults turns "unknown key refused" into "whole option
 * silently dropped", which is worse than the lenient decode it replaced. ban-ts-comment and
 * no-restricted-types both had that shape and were fixed for it (#4a4yse4).
 *
 * Each row is a pair. The baseline is the smallest options value the decoder accepts, and it must
 * decode; without it, a probe refused for some other reason (a required key missing, a mode string
 * expected) would pass as a refusal. The probe is the baseline plus one key no schema declares, and
 * it must be refused with an error naming that key.
 */

// unknownOptionKey is a key no rule declares, spelled so that no case-insensitive match can rescue it.
const unknownOptionKey = "cohereUnknownOptionKey"

// lenientOptionRules are the rules whose upstream schema leaves the top-level options object open,
// so ESLint, and this, loads an unknown key there. Their probe must decode, which pins the leniency
// as a decision rather than an accident. The sites are in lenientOptionDecodes with the schema each
// one checked.
var lenientOptionRules = map[string]bool{
	"react/forbid-prop-types":       true,
	"react/jsx-no-useless-fragment": true,
	"react/no-danger":               true,
	"react/style-prop-object":       true,
}

// optionListModes are the first elements tried for a DecodeOptionList rule that refuses `[{}]`,
// because its first element is a mode string and its object comes second. The first that decodes
// with an empty object after it is the baseline.
var optionListModes = []string{`"always"`, `"as-needed"`, `"never"`, `"functions"`, `"anyOrder"`, `"^[a-z]+$"`}

// TestEveryDecoderRefusesAnUnknownTopLevelKey probes the object every decoder reads first.
func TestEveryDecoderRefusesAnUnknownTopLevelKey(test *testing.T) {
	test.Parallel()
	probed, lenient, skipped := 0, 0, []string{}
	for _, registration := range rule.Registered() {
		name := registration.Name
		baseline, probe, decode := topLevelProbe(registration)
		if decode == nil {
			continue
		}
		if _, decodeError := decode(baseline); decodeError != nil {
			skipped = append(skipped, name)
			continue
		}
		_, decodeError := decode(probe)
		if lenientOptionRules[name] {
			lenient++
			if decodeError != nil {
				test.Errorf(
					"%s: upstream's schema leaves its options object open, and %s was refused: %v",
					name,
					probe,
					decodeError,
				)
			}
			continue
		}
		probed++
		if decodeError == nil {
			test.Errorf("%s: %s decoded, and the unknown key was dropped without a word", name, probe)
			continue
		}
		if !strings.Contains(decodeError.Error(), unknownOptionKey) {
			test.Errorf("%s: %s was refused, but not for the key: %v", name, probe, decodeError)
		}
	}
	test.Logf("%d decoders refused the unknown key, %d accepted it as upstream does, %d have no baseline here: %v",
		probed, lenient, len(skipped), skipped)
	if lenient != len(lenientOptionRules) {
		test.Errorf(
			"probed %d of the %d lenient rules, so a lenient rule was renamed or lost its decoder",
			lenient,
			len(lenientOptionRules),
		)
	}
	// About 190 registrations carry a decoder. Under 150 probed means the baselines stopped decoding
	// for most of them, and the refusals above stopped meaning anything.
	if probed < 150 {
		test.Fatalf("only %d decoders were probed, so this check proved little", probed)
	}
}

// topLevelProbe builds a registration's baseline and probe, and the decoder to run them through, or a
// nil decoder for a rule that takes no options or reads paths and so needs a real config to decode.
func topLevelProbe(registration rule.Entry) (baseline []byte, probe []byte, decode func([]byte) (rule.Bound, error)) {
	object := `{}`
	probeObject := `{"` + unknownOptionKey + `": true}`
	decode = decoderOf(registration)
	switch registration.Arity {
	case rule.OptionArityOne:
		return []byte(object), []byte(probeObject), decode
	case rule.OptionArityList:
		if _, decodeError := decode([]byte(`[` + object + `]`)); decodeError == nil {
			return []byte(`[` + object + `]`), []byte(`[` + probeObject + `]`), decode
		}
		for _, mode := range optionListModes {
			if _, decodeError := decode([]byte(`[` + mode + `, ` + object + `]`)); decodeError == nil {
				return []byte(
					`[` + mode + `, ` + object + `]`,
				), []byte(`[` + mode + `, ` + probeObject + `]`), decode
			}
		}
		return []byte(`[` + object + `]`), []byte(`[` + probeObject + `]`), decode
	case rule.OptionArityNone, rule.OptionArityAt:
	}
	return nil, nil, nil
}

// decoderOf is a registration's decoder as these probes call it, binding its rule to what it decodes, or nil
// for a rule that takes no options or reads paths and so needs a real config to decode.
func decoderOf(registration rule.Entry) func(raw []byte) (rule.Bound, error) {
	switch registration.Arity {
	case rule.OptionArityOne, rule.OptionArityList:
		return func(raw []byte) (rule.Bound, error) { return registration.Bind(raw, rule.OptionsBase{}) }
	case rule.OptionArityNone, rule.OptionArityAt:
	}
	return nil
}

// nestedOptionCase is one object below the top level, whose schema closes it too.
type nestedOptionCase struct {
	rule     string
	baseline string
	probe    string
	// refusal is what the error must contain; the unknown key unless the case is about spelling.
	refusal string
}

// nestedOptionCases reach the objects a top-level probe cannot: list entries, a polymorphic value's
// object form, and an option element after a mode string. Each is a decode this task converted.
var nestedOptionCases = []nestedOptionCase{
	{
		rule:     "no-restricted-globals",
		baseline: `[{"name": "event", "message": "m"}]`,
		probe:    `[{"name": "event", "mesage": "m"}]`,
		refusal:  "mesage",
	},
	{
		rule:     "no-restricted-globals",
		baseline: `[{"globals": ["event"]}]`,
		probe:    `[{"globals": ["event"], "checkGlobalObjects": true}]`,
		refusal:  "checkGlobalObjects",
	},
	{
		rule:     "no-restricted-imports",
		baseline: `[{"paths": [{"name": "lodash"}]}]`,
		probe:    `[{"paths": [{"name": "lodash", "importNames": ["map"], "mesage": "m"}]}]`,
		refusal:  "mesage",
	},
	{
		rule:     "no-restricted-imports",
		baseline: `[{"patterns": [{"group": ["lodash/*"]}]}]`,
		probe:    `[{"patterns": [{"group": ["lodash/*"], "mesage": "m"}]}]`,
		refusal:  "mesage",
	},
	{
		rule:     "no-restricted-properties",
		baseline: `[{"object": "Math", "property": "pow"}]`,
		probe:    `[{"object": "Math", "propery": "pow"}]`,
		refusal:  "propery",
	},
	{
		rule:     "no-restricted-exports",
		baseline: `{"restrictDefaultExports": {"direct": true}}`,
		probe:    `{"restrictDefaultExports": {"directly": true}}`,
		refusal:  "directly",
	},
	{
		rule:     "react/forbid-elements",
		baseline: `{"forbid": [{"element": "button"}]}`,
		probe:    `{"forbid": [{"element": "button", "mesage": "m"}]}`,
		refusal:  "mesage",
	},
	{
		rule:     "react/forbid-dom-props",
		baseline: `{"forbid": ["id"]}`,
		probe:    `{"forbid": ["id"], "forbidden": ["id"]}`,
		refusal:  "forbidden",
	},
	{
		rule:     "@typescript-eslint/no-restricted-types",
		baseline: `{"types": {"Foo": {"message": "m"}}}`,
		probe:    `{"types": {"Foo": {"mesage": "m"}}}`,
		refusal:  "mesage",
	},
	{
		rule:     "@typescript-eslint/ban-ts-comment",
		baseline: `{"ts-ignore": {"descriptionFormat": "^: "}}`,
		probe:    `{"ts-ignore": {"descriptionFormt": "^: "}}`,
		refusal:  "descriptionFormt",
	},
	{
		rule:     "@typescript-eslint/no-misused-promises",
		baseline: `{"checksVoidReturn": {"arguments": false}}`,
		probe:    `{"checksVoidReturn": {"argument": false}}`,
		refusal:  "argument",
	},
	{
		rule:     "@typescript-eslint/no-misused-promises",
		baseline: `{"checksVoidReturn": false}`,
		probe:    `{"checksVoidReturnOpts": {"arguments": false}}`,
		refusal:  "checksVoidReturnOpts",
	},
	{
		rule:     "@typescript-eslint/no-floating-promises",
		baseline: `{"allowForKnownSafePromises": [{"from": "file", "name": "Safe"}]}`,
		probe:    `{"allowForKnownSafePromises": [{"from": "file", "name": "Safe", "paths": "x"}]}`,
		refusal:  "paths",
	},
	{
		rule:     "@typescript-eslint/only-throw-error",
		baseline: `{"allow": [{"from": "file", "name": "Thrown"}]}`,
		probe:    `{"allow": [{"from": "file", "name": "Thrown", "paths": "x"}]}`,
		refusal:  "paths",
	},
	{
		rule:     "@typescript-eslint/prefer-promise-reject-errors",
		baseline: `{"allow": [{"from": "file", "name": "Rejected"}]}`,
		probe:    `{"allow": [{"from": "file", "name": "Rejected", "paths": "x"}]}`,
		refusal:  "paths",
	},
	{
		rule:     "@typescript-eslint/prefer-nullish-coalescing",
		baseline: `{"ignorePrimitives": {"string": true}}`,
		probe:    `{"ignorePrimitives": {"strings": true}}`,
		refusal:  "strings",
	},
	{
		rule:     "no-shadow-restricted-names",
		baseline: `{"reportGlobalThis": false}`,
		probe:    `{"allowGlobalThis": true}`,
		refusal:  "allowGlobalThis",
	},
	{
		rule:     "base/security-require-context-access",
		baseline: `{"requirements": [{"contextKey": "user", "requiresAny": ["Authenticated"]}]}`,
		probe:    `{"requirements": [{"contextKey": "user", "requiresAny": ["Authenticated"], "requireAll": true}]}`,
		refusal:  "requireAll",
	},

	// Spelling, which a tag now declares: a key that matches its field only case-insensitively.
	{
		rule:     "no-empty",
		baseline: `{"allowEmptyCatch": true}`,
		probe:    `{"AllowEmptyCatch": true}`,
		refusal:  "AllowEmptyCatch",
	},
	{
		rule:     "@typescript-eslint/restrict-plus-operands",
		baseline: `{"allowAny": true}`,
		probe:    `{"allowany": true}`,
		refusal:  "allowany",
	},
	{
		rule:     "@typescript-eslint/switch-exhaustiveness-check",
		baseline: `{"requireDefaultForNonUnion": true}`,
		probe:    `{"RequireDefaultForNonUnion": true}`,
		refusal:  "RequireDefaultForNonUnion",
	},
}

// TestTheShoutingRuleRefusesAnAllowList pins that shouting has no per-project allow list
// (#4b337jk), so the safe list in internal/text_rules/shouting is the one place an acronym is
// earned. A config that still writes `allow` is refused by name through the real config layer
// rather than loaded and ignored, which would leave its author believing the words were silenced.
// The bare severity is the control, so the refusal is about the option, not the rule.
func TestTheShoutingRuleRefusesAnAllowList(test *testing.T) {
	test.Parallel()
	const shoutingRule = "nexus/consistency-no-shouting"
	if _, decodeError := optionsThroughTheConfigurationLayer(test, shoutingRule, `"error"`); decodeError != nil {
		test.Fatalf("%s refused a bare severity, so the refusal below proves nothing: %v", shoutingRule, decodeError)
	}
	_, decodeError := optionsThroughTheConfigurationLayer(test, shoutingRule, `["error", {"allow": ["WIDGET"]}]`)
	if decodeError == nil {
		test.Fatalf("%s loaded an `allow` list, a per-project vocabulary the ruling removed", shoutingRule)
	}
	for _, want := range []string{shoutingRule, "takes no options", `"allow"`} {
		if !strings.Contains(decodeError.Error(), want) {
			test.Errorf("the refusal does not name %q, so the author cannot tell what to remove: %v", want, decodeError)
		}
	}
}

// TestTheEnvironmentVariableRuleRefusesAnEntryThatIsNoName: buildInlinedEnvironmentVariables lists the names a build
// inlines, so an entry no `process.env.NAME` can spell is refused through the real config layer, naming the rule, the
// entry and its value. An empty name is the one that matters: a computed key's name is empty, so listing it would
// leave every computed read alone. A valid list loads, as the control.
func TestTheEnvironmentVariableRuleRefusesAnEntryThatIsNoName(test *testing.T) {
	test.Parallel()
	const environmentVariableRule = "nexus/correctness-require-environment-variable"
	valid := `["error", {"buildInlinedEnvironmentVariables": ["STRUCTURE_ENV", "NEXT_PHASE", "_private2"]}]`
	if _, decodeError := optionsThroughTheConfigurationLayer(test, environmentVariableRule, valid); decodeError != nil {
		test.Fatalf("%s refused a list of valid names, so the refusals below prove nothing: %v",
			environmentVariableRule, decodeError)
	}
	refused := []struct {
		name  string
		entry string
		want  string
	}{
		{"an empty name", `""`, `buildInlinedEnvironmentVariables[1] is ""`},
		{"a name with a space", `"has space"`, `buildInlinedEnvironmentVariables[1] is "has space"`},
		{"a name opening with a digit", `"2FA_SECRET"`, `buildInlinedEnvironmentVariables[1] is "2FA_SECRET"`},
	}
	for _, refusedCase := range refused {
		test.Run(refusedCase.name, func(test *testing.T) {
			test.Parallel()
			value := `["error", {"buildInlinedEnvironmentVariables": ["STRUCTURE_ENV", ` + refusedCase.entry + `]}]`
			_, decodeError := optionsThroughTheConfigurationLayer(test, environmentVariableRule, value)
			if decodeError == nil {
				test.Fatalf("%s loaded %s, which is no environment variable name", environmentVariableRule, value)
			}
			for _, want := range []string{environmentVariableRule, refusedCase.want} {
				if !strings.Contains(decodeError.Error(), want) {
					test.Errorf("the refusal does not name %q, so the author cannot tell what to fix: %v", want,
						decodeError)
				}
			}
		})
	}
}

func TestEveryNestedOptionObjectRefusesAnUnknownKey(test *testing.T) {
	test.Parallel()
	registrations := map[string]rule.Entry{}
	for _, registration := range rule.Registered() {
		registrations[registration.Name] = registration
	}
	for _, testCase := range nestedOptionCases {
		test.Run(testCase.rule+" "+testCase.refusal, func(test *testing.T) {
			test.Parallel()
			registration, registered := registrations[testCase.rule]
			if !registered {
				test.Fatalf("%s is not registered under that name", testCase.rule)
			}
			decode := decoderOf(registration)
			if decode == nil {
				test.Fatalf("%s registers neither Decode nor DecodeOptionList", testCase.rule)
			}
			if _, decodeError := decode([]byte(testCase.baseline)); decodeError != nil {
				test.Fatalf(
					"baseline %s was refused, so the probe could be refused for that instead: %v",
					testCase.baseline,
					decodeError,
				)
			}
			_, decodeError := decode([]byte(testCase.probe))
			if decodeError == nil {
				test.Fatalf("%s decoded, and %q did nothing", testCase.probe, testCase.refusal)
			}
			if !strings.Contains(decodeError.Error(), testCase.refusal) {
				test.Fatalf(
					"%s was refused, but the error does not name %q: %v",
					testCase.probe,
					testCase.refusal,
					decodeError,
				)
			}
		})
	}
}
