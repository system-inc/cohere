package rules

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// A disable comment over the line, or behind it, in each source below.
const (
	silencedAbove  = "// cohere-disable-next-line nexus/swept-word -- kept\n"
	silencedBehind = " // cohere-disable-line nexus/swept-word -- kept"
)

// TestAFixOverSilencedCodeIsMadeOrHeld: a rule's own fix over a line whose finding another rule's comment silences is
// made where the code stays or goes, and held where a part of it lands on another line.
func TestAFixOverSilencedCodeIsMadeOrHeld(test *testing.T) {
	test.Parallel()
	always := core.LogicalAssignmentAlways
	assignments := core.LogicalAssignmentOperatorsOptions{Require: &always, EnforceForIfStatements: true}
	separately := typescript.ConsistentTypeImportsOptions{
		Prefer: typescript.ConsistentTypeImportsPreferTypeImports, DisallowTypeAnnotations: true,
		FixStyle: typescript.ConsistentTypeImportsFixStyleSeparate,
	}
	for _, row := range []struct {
		name, word, want, source string
		run                      func(test *testing.T, source string) rule_testing.Result
	}{
		{"an interface made a record", "interface", "made: gone",
			silencedAbove + "interface Foo {\n    [k: string]: A.Foo;\n}\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTyped(test, typescript.ConsistentIndexedObjectStyle, "Probe.ts", source)
			}},
		{"an if made an assignment", "if", "made: gone", silencedAbove + "if (a)\n    a = b;\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, core.LogicalAssignmentOperators, "Probe.ts", source,
					assignments)
			}},
		{"a method made a property", "async", "made: covered", "({ async foo() { return; } })" + silencedBehind + "\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, core.ObjectShorthand, "Probe.ts", source,
					core.ObjectShorthandSettings{Mode: core.ObjectShorthandNever})
			}},
		{"a call made a spread", "Object", "made: gone", silencedAbove + "Object.assign({\n});\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTyped(test, core.PreferObjectSpread, "Probe.ts", source)
			}},
		{"an exported interface made a type", "export", "made: covered",
			"export default interface Shelf { size: number }" + silencedBehind + "\nread();\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentTypeDefinitions, "Probe.ts", source,
					typescript.ConsistentTypeDefinitionsOptions{Style: typescript.ConsistentTypeDefinitionsType})
			}},
		{"an exported interface over several lines, its export written below them", "export", "held: moved",
			"export default interface Shelf {" + silencedBehind + "\n    size: number;\n    title: string;\n}\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentTypeDefinitions, "Probe.ts", source,
					typescript.ConsistentTypeDefinitionsOptions{Style: typescript.ConsistentTypeDefinitionsType})
			}},
		{"an assertion written as a type argument far above", "Record", "held: moved",
			"['a'].reduce(\n    (all, name) => ({\n        ...all,\n        [name]: true,\n    }),\n" +
				"    <Record<string, boolean>>{}," + silencedBehind + "\n);\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTyped(test, typescript.PreferReduceTypeParameter, "Probe.ts", source)
			}},
		{"an import made into two, the finding on its module", "Shelf", "held",
			"import First, { read } from './Shelf';" + silencedBehind + "\nexport const all: First[] = read();\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentTypeImports, "Probe.ts",
					source, separately)
			}},
		{"a type argument taken to another line, its class left", "Foo", "held",
			"const a = new\n    Foo<string>" + silencedBehind + "\n    ();\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentGenericConstructors, "Probe.ts",
					source,
					typescript.ConsistentGenericConstructorsOptions{
						Mode: typescript.ConsistentGenericConstructorsTypeAnnotation,
					})
			}},
		{"a default import taken to a line above, a name left", "import", "held",
			"import Shelf, { read } from './Shelf';" + silencedBehind + "\nexport const all: Shelf[] = read();\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentTypeImports, "Probe.ts",
					source, separately)
			}},
		{"a returned object, the return alone on its line", "return", "made: gone",
			"const foo = () => {\n    return {" + silencedBehind + "\n        bar: 1,\n    };\n};\n", runArrowBody},
		{"a returned call, whose name stays", "return", "made: gone",
			"const foo = () => {\n    return bar(" + silencedBehind + "\n        1,\n    );\n};\n", runArrowBody},
		{"one half of an export taken to a line above, its comment behind", "export", "held: split",
			"interface Mode {}\nconst first = 1;\nexport { first, Mode };" + silencedBehind + "\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTyped(test, typescript.ConsistentTypeExports, "Probe.ts", source)
			}},
		{"one half of an import taken to a line above, its comment behind", "import", "held: split",
			"import { readFileSync, Stats, Mode } from './Shelf';" + silencedBehind + "\n" +
				"export const read: Stats | Mode = readFileSync();\n",
			func(test *testing.T, source string) rule_testing.Result {
				return rule_testing.RunTypedWithOptions(test, typescript.ConsistentTypeImports, "Probe.ts",
					source, separately)
			}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectSilencedCode(test, row.run(test, row.source), row.word, row.want)
		})
	}
}

// runArrowBody runs arrow-body-style, which takes a lone return out of its block.
func runArrowBody(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTyped(test, core.ArrowBodyStyle, "Probe.ts", strings.TrimSpace(source)+"\n")
}
