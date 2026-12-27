package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
)

// Two rules read a hook's declaration in another file to judge a variable in this one:
// structure/consistency-require-api-hook-result-name judges the variable where the hook is an Api's, and
// structure/react-hook-require-result-naming where it isn't. So an edit to the hook's file or to the function's class
// alone moves the finding from one rule to the other, with the judged file's bytes as they were, and a verdict replayed
// from before it would be stale in one of them whichever way it went. Each row edits one such file and holds a warm run
// to a cold one, and the same edit made to a comment replays both.

// apiHookReuseProject is Panel.tsx holding what useShelf returns for an Api's function. It reaches the hook and the
// class through a file between.
func apiHookReuseProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": `{
    "compilerOptions": {
        "target": "ES2022", "lib": ["ES2022"], "module": "esnext", "moduleResolution": "bundler",
        "jsx": "preserve", "strict": true, "noEmit": true
    },
    "include": ["./*.ts", "./*.tsx"]
}`,
		"Functions.ts": apiHookReuseFunctions("ApiReadFunction"),
		"Hooks.ts":     apiHookReuseHooks("useShelfThing"),
		"Barrel.ts":    "export * from \"./Hooks\";\n",
		"Apis.ts": "import { make } from \"./Functions\";\n" +
			"export const ShelfApi = { Read: make() };\n",
		"Panel.tsx": "import { useShelf } from \"./Barrel\";\nimport { ShelfApi } from \"./Apis\";\n" +
			"export function Panel() {\n    const widget = useShelf(ShelfApi.Read);\n    return widget;\n}\n",
	})
}

// apiHookReuseFunctions is Functions.ts, whose make returns a class of the name given.
func apiHookReuseFunctions(class string) string {
	return "export class " + class + " { readonly isRead = true; }\nexport const make = () => new " + class + "();\n"
}

// apiHookReuseHooks is Hooks.ts, which declares the hook by the name given and exports it as useShelf.
func apiHookReuseHooks(hook string) string {
	return "function " + hook + "(given: object): string { return String(given); }\nexport { " + hook + " as " +
		"useShelf };\n"
}

func TestAnEditToAHooksDeclarationReachesBothRulesOnItsResult(test *testing.T) {
	test.Parallel()
	const older = "hookResultNamingMismatch"
	const newer = "requireFunctionName"
	for name, row := range map[string]struct {
		file          string
		first, second string
		before, after []string
		isReplayed    bool
	}{
		"a hook becomes an Api's": {
			file: "Hooks.ts", first: apiHookReuseHooks("useShelfThing"), second: apiHookReuseHooks("useShelfApiRead"),
			before: []string{older}, after: []string{newer},
		},
		"a hook stops being an Api's": {
			file: "Hooks.ts", first: apiHookReuseHooks("useShelfApiRead"), second: apiHookReuseHooks("useShelfThing"),
			before: []string{newer}, after: []string{older},
		},
		"the function's class becomes Nexus's": {
			file: "Functions.ts", first: apiHookReuseFunctions("PlainFunction"),
			second: apiHookReuseFunctions("ApiReadFunction"),
			before: []string{older}, after: []string{newer},
		},
		"the function's class stops being Nexus's": {
			file: "Functions.ts", first: apiHookReuseFunctions("ApiReadFunction"),
			second: apiHookReuseFunctions("PlainFunction"),
			before: []string{newer}, after: []string{older},
		},
		"a comment on the hook": {
			file: "Hooks.ts", first: apiHookReuseHooks("useShelfApiRead"),
			second: "// What a shelf holds.\n" + apiHookReuseHooks("useShelfApiRead"),
			before: []string{newer}, after: []string{newer}, isReplayed: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := apiHookReuseProject(test)
			write := func(contents string) {
				if writeError := os.WriteFile(filepath.Join(root, row.file), []byte(contents),
					0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			// A class row judges a hook that is an Api's throughout.
			if row.file == "Functions.ts" {
				hooks := filepath.Join(root, "Hooks.ts")
				if writeError := os.WriteFile(hooks, []byte(apiHookReuseHooks("useShelfApiRead")),
					0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			on := settings.RuleSetting{Severity: settings.SeverityError}
			configuration := &settings.Configuration{Root: root, Rules: map[string]settings.RuleSetting{
				structure.ConsistencyRequireApiHookResultName.Name: on, structure.ReactHookRequireResultNaming.Name: on,
			}}
			counters := map[string]*countingRule{}
			rules := apiHookResultRules(test, counters)
			key := program.HashRuleSet([]string{"fixture"})

			write(row.first)
			first, recorded, shapes := spreadWalk(test, root, rules, configuration, key, nil, nil)
			if got := exactFindings(first, "Panel.tsx"); !reflect.DeepEqual(got, row.before) {
				test.Fatalf("the recorded run finds %v, want %v", got, row.before)
			}
			write(row.second)
			for _, counter := range counters {
				counter.ran = map[string]int{}
			}
			warm, _, _ := spreadWalk(test, root, rules, configuration, key, recorded, shapes)
			ran := map[string]int{}
			for ruleName, counter := range counters {
				ran[ruleName] = counter.snapshot()["Panel.tsx"]
			}
			cold, _, _ := spreadWalk(test, root, rules, configuration, key, nil, nil)
			if got := exactFindings(cold, "Panel.tsx"); !reflect.DeepEqual(got, row.after) {
				test.Fatalf("a cold run after the edit finds %v, want %v", got, row.after)
			}
			if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
				test.Errorf("a warm run after the edit differs from a cold one:\n warm %v\n cold %v",
					diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
			}
			for ruleName, count := range ran {
				if (count == 0) != row.isReplayed {
					test.Errorf("%s ran on Panel.tsx %d times, want it replayed to be %t", ruleName, count,
						row.isReplayed)
				}
			}
		})
	}
}

// apiHookResultRules are the two registered rules, each counted under its name in counters.
//
// Mutates: counters each rule's counter is added under the rule's name
func apiHookResultRules(test *testing.T, counters map[string]*countingRule) []rule.Entry {
	test.Helper()
	var rules []rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == structure.ConsistencyRequireApiHookResultName.Name ||
			registered.Name == structure.ReactHookRequireResultNaming.Name {
			counters[registered.Name] = &countingRule{ran: map[string]int{}}
			rules = append(rules, counters[registered.Name].wrap(registered))
		}
	}
	if len(rules) != 2 {
		test.Fatalf("%d of the two rules are registered, so this proves nothing", len(rules))
	}
	return rules
}
