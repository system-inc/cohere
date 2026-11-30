package tailwind

import (
	"sort"
	"strings"
	"testing"
)

// classListOracles are the `getClassList()` captures BuildClassList is held to: the public theme and a
// synthetic one, on every machine. Two themes rather than one is what shows the list is built from the
// run's theme rather than from one measurement: they declare different `@theme` and `@utility` content, so
// a list carried over from either fails the other. The synthetic theme holds the shapes the public one
// doesn't write; see its header.
//
// Each is kept as plain parts under 50 KB (#7nf1r8v), a class to a line. Regenerate from the repository
// root with, R being any directory whose node_modules holds tailwindcss 4.3.3:
//
//	T=internal/lint/rules/tailwind/tools
//	D=internal/lint/rules/tailwind/collapse/testdata
//	node $T/generate_suggestions/class_list.mjs $D/public_theme/theme.css --resolve-root $R \
//	    | go run ./$T/fixture_parts $D/class_list_public
//	node $T/generate_suggestions/class_list.mjs $D/class_list_theme/theme.css --resolve-root $R \
//	    | go run ./$T/fixture_parts $D/class_list_synthetic
var classListOracles = []struct {
	name string
	file string
}{
	{name: "public", file: "class_list_public.json"},
	{name: "synthetic", file: "class_list_synthetic.json"},
}

// TestClassListAgreesWithTailwind holds BuildClassList to Tailwind's own class list, class for class,
// with each class's modifiers compared as a set.
func TestClassListAgreesWithTailwind(test *testing.T) {
	test.Parallel()
	for _, oracle := range classListOracles {
		test.Run(oracle.name, func(test *testing.T) {
			test.Parallel()
			entryPoint, expected := readClassListOracle(test, oracle.file)
			system := oracleSystem(test, entryPoint)

			actual := map[string]string{}
			for _, entry := range BuildClassList(system) {
				actual[entry.Name] = sortedModifiers(entry.Modifiers)
			}

			var missing []string
			var extra []string
			var modifierDifferences []string
			for name, modifiers := range expected {
				got, listed := actual[name]
				if !listed {
					missing = append(missing, name)
					continue
				}
				if got != modifiers {
					modifierDifferences = append(modifierDifferences, name+": Tailwind ["+modifiers+"], ours ["+got+"]")
				}
			}
			for name := range actual {
				if _, listed := expected[name]; !listed {
					extra = append(extra, name)
				}
			}
			reportClassListDifference(test, "listed by Tailwind and missing here", missing)
			reportClassListDifference(test, "listed here and not by Tailwind", extra)
			reportClassListDifference(test, "listed by both with different modifiers", modifierDifferences)
			test.Logf("%d classes, %d listed alike", len(expected), len(expected)-len(missing)-len(modifierDifferences))
		})
	}
}

// readClassListOracle reads one capture: the entry point its header names and every class with its
// modifiers, space-joined and sorted.
func readClassListOracle(test *testing.T, name string) (string, map[string]string) {
	test.Helper()
	entryPoint := ""
	classes := map[string]string{}
	for _, line := range oracleLines(test, name) {
		if header, isHeader := strings.CutPrefix(line, "# "); isHeader {
			if _, after, found := strings.Cut(header, " entry "); found {
				entryPoint = after
			}
			continue
		}
		className, modifiers, _ := strings.Cut(line, "\t")
		classes[className] = modifiers
	}
	if len(classes) == 0 {
		test.Fatalf("%s holds no classes", name)
	}
	return entryPoint, classes
}

func sortedModifiers(modifiers []string) string {
	sorted := append([]string(nil), modifiers...)
	sort.Strings(sorted)
	return strings.Join(sorted, " ")
}

// reportClassListDifference fails with the first few of one kind of difference and how many there are.
func reportClassListDifference(test *testing.T, kind string, names []string) {
	test.Helper()
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	shown := names
	if len(shown) > 20 {
		shown = shown[:20]
	}
	test.Errorf("%d classes %s, starting with:\n  %s", len(names), kind, strings.Join(shown, "\n  "))
}
