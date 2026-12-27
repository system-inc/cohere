package registry

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// literalTextOptionsRule is the rule whose names option these tests load through the real config layer.
const literalTextOptionsRule = "structure/localization-no-literal-text"

// literalTextOptionsFiles is a project reading its words through Structure, whose page gives a component an attribute
// off the rule's own list.
var literalTextOptionsFiles = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve",
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`,
	"libraries/structure/source/localization/hooks/useTranslations.ts": "export function useTranslations<T extends " +
		"object>(defaultTranslations: T): T {\n    return defaultTranslations;\n}\n",
	"source/Jsx.d.ts": "declare namespace JSX {\n    interface Element {}\n" +
		"    interface IntrinsicElements {\n        [name: string]: Record<string, unknown>;\n    }\n}\n",
	"source/pages/Page.tsx": "function Card(properties: Record<string, unknown>): JSX.Element {\n" +
		"    return <div>{String(properties.caption)}</div>;\n}\n" +
		"export function Page() {\n    return <Card caption=\"Welcome\" />;\n}\n",
}

// TestTheLiteralTextRuleReadsTheNamesItsConfigurationAdds: a name the config's `names` lists reaches the rule through
// the real config layer, so an attribute of that name holding English is reported, and the rule's own list without it
// leaves the attribute alone, as the control.
func TestTheLiteralTextRuleReadsTheNamesItsConfigurationAdds(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name  string
		value string
		want  []string
	}{
		{"the rule's own list", `"error"`, nil},
		{"a name the config adds", `["error", {"names": ["caption"]}]`, []string{"literalAttribute"}},
	}
	for _, optionsCase := range cases {
		test.Run(optionsCase.name, func(test *testing.T) {
			test.Parallel()
			bound, decodeError := optionsThroughTheConfigurationLayer(test, literalTextOptionsRule, optionsCase.value)
			if decodeError != nil {
				test.Fatalf("%s refused %s: %v", literalTextOptionsRule, optionsCase.value, decodeError)
			}
			result := rule_testing.RunTypedVerbatimFilesBound(test, bound, literalTextOptionsFiles,
				"source/pages/Page.tsx")
			if optionsCase.want == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, optionsCase.want...)
		})
	}
}

// TestTheLiteralTextRuleRefusesANameNoAttributeHas: an entry of `names` that is empty or holds whitespace is no
// attribute or key anyone writes, so it is refused through the real config layer, naming the rule, the entry and its
// value, rather than loading and reading nothing more.
func TestTheLiteralTextRuleRefusesANameNoAttributeHas(test *testing.T) {
	test.Parallel()
	refused := []struct {
		name  string
		entry string
		want  string
	}{
		{"an empty name", `""`, `names[1] is ""`},
		{"a name with a space", `"button text"`, `names[1] is "button text"`},
	}
	for _, refusedCase := range refused {
		test.Run(refusedCase.name, func(test *testing.T) {
			test.Parallel()
			value := `["error", {"names": ["caption", ` + refusedCase.entry + `]}]`
			_, decodeError := optionsThroughTheConfigurationLayer(test, literalTextOptionsRule, value)
			if decodeError == nil {
				test.Fatalf("%s loaded %s, which names no attribute", literalTextOptionsRule, value)
			}
			for _, want := range []string{literalTextOptionsRule, refusedCase.want} {
				if !strings.Contains(decodeError.Error(), want) {
					test.Errorf("the refusal does not name %q, so the author cannot tell what to fix: %v", want,
						decodeError)
				}
			}
		})
	}
}
