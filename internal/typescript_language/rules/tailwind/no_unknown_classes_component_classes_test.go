package tailwind

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixtures for `detectComponentClasses`, upstream's option for classes a project's own
// stylesheets define under `@layer components`. Each case states what upstream 4.11.0 does with the
// same graph (custom-component-classes.async.v4.js and no-unknown-classes.js).

// componentFixtureStylesheetPath is the stylesheet the fixture root imports, beside it.
const componentFixtureStylesheetPath = "app/_theme/styles/components.css"

// componentFixtureStylesheet defines a class under every layer shape the detection tells apart.
const componentFixtureStylesheet = `@layer components {
    .card {
        padding: 1rem;
    }
    .card-list > .card-item,
    .badge:not(.badge-muted) {
        color: red;
    }
    @media (width >= 40rem) {
        .wide-card {
            display: grid;
        }
    }
    .panel {
        & .panel-title {
            font-weight: bold;
        }
    }
}

@layer base {
    .base-only {
        color: blue;
    }
    @layer components {
        .nested-components {
            color: green;
        }
    }
}

.no-layer {
    color: black;
}
`

// componentOutsideStylesheetPath is a stylesheet in the project that the graph never imports, the
// shape of a stylesheet a `.tsx` file imports on its own.
const componentOutsideStylesheetPath = "app/outside.css"

const componentOutsideStylesheet = `@layer components {
    .outside-card {
        padding: 2rem;
    }
}
`

// componentLayerImportFiles are stylesheets the root imports with a `layer` modifier, each defining a
// class under no `@layer` block of its own, so the modifier alone decides its layer. The components
// one imports a further stylesheet plainly, which stays in the layer its importer was put in, and the
// base one holds a `components` block, which a `base` import keeps from being outermost.
var componentLayerImportFiles = map[string]string{
	"app/_theme/styles/imported-components.css": `@import "./imported-deeper.css";

.imported-card {
    padding: 1rem;
}
`,
	"app/_theme/styles/imported-deeper.css": `.deeper-card {
    padding: 1rem;
}
`,
	"app/_theme/styles/imported-base.css": `.imported-base-card {
    padding: 1rem;
}

@layer components {
    .base-wrapped-card {
        padding: 1rem;
    }
}
`,
	"app/_theme/styles/imported-anonymous.css": `.imported-anonymous-card {
    padding: 1rem;
}
`,
}

// componentFixtureFiles is the project: the fixture root importing the components stylesheet, and
// the layer-imported and outside stylesheets beside them.
func componentFixtureFiles(fileName string, source string, root string) map[string]string {
	files := map[string]string{
		fileName:                       source,
		unknownFixtureStylesheetPath:   root,
		componentFixtureStylesheetPath: componentFixtureStylesheet,
		componentOutsideStylesheetPath: componentOutsideStylesheet,
	}
	for path, stylesheet := range componentLayerImportFiles {
		files[path] = stylesheet
	}
	return files
}

// componentFixtureRoot is the fixture root stylesheet with the components stylesheet imported plainly
// and the others under each form of the `layer` modifier.
const componentFixtureRoot = unknownFixtureStylesheet + `

@import "./components.css";
@import "./imported-components.css" layer(components);
@import "./imported-base.css" layer(base);
@import "./imported-anonymous.css" layer;
`

func runComponentFixture(test *testing.T, className string, options *NoUnknownClassesOptions) rule_testing.Result {
	test.Helper()
	source := `const element = <div className="` + className + `" />;`
	return runUnknownFixtureWithFiles(test, "Component.tsx",
		componentFixtureFiles("Component.tsx", source, componentFixtureRoot), options)
}

// expectUnknownClasses asserts count unknown-class findings by their message id, so a design system that
// failed to load, which reports `designSystemUnavailable` once, never passes for a reported class.
func expectUnknownClasses(test *testing.T, result rule_testing.Result, count int) {
	test.Helper()
	if count == 0 {
		rule_testing.ExpectClean(test, result)
		return
	}
	rule_testing.ExpectFindings(test, result, slices.Repeat([]string{"unknownClass"}, count)...)
}

// TestComponentClassesAreUnknownWithoutTheOption is the baseline: the option is off by default, as
// upstream has it, and with it off a component class is reported like any other class Tailwind does
// not define. Without this, the silent cases below could pass on a rule that never reports them.
func TestComponentClassesAreUnknownWithoutTheOption(test *testing.T) {
	test.Parallel()
	for _, className := range []string{"card", "hover:card"} {
		test.Run(className, func(test *testing.T) {
			test.Parallel()
			expectUnknownClasses(test, runComponentFixture(test, className, nil), 1)
			off := NoUnknownClassesOptions{DetectComponentClasses: false}
			expectUnknownClasses(test, runComponentFixture(test, className, &off), 1)
		})
	}
}

func TestComponentClassesAreKnownWithTheOption(test *testing.T) {
	test.Parallel()
	options := NoUnknownClassesOptions{DetectComponentClasses: true}
	cases := []struct {
		name      string
		className string
		count     int
	}{
		// Each class a selector under an outermost `components` layer names.
		{"a class in the block", "card", 0},
		{"both classes of a complex selector", "card-list card-item", 0},
		{"a class in a selector list", "badge", 0},
		{"a class inside :not()", "badge-muted", 0},
		{"a class under @media in the block", "wide-card", 0},
		{"a class in a rule nested in the block", "panel panel-title", 0},
		// Upstream's `^(?:.*:)?name$`: any variants in front.
		{"a variant", "hover:card", 0},
		{"stacked variants", "md:hover:card", 0},
		{"an arbitrary variant", "[&>p]:card", 0},
		// Still reported: no outermost `components` layer, or no such class.
		{"a class under @layer base", "base-only", 1},
		{"a components layer nested inside base", "nested-components", 1},
		{"a class under no layer", "no-layer", 1},
		{"a class only a stylesheet outside the graph defines", "outside-card", 1},
		{"a component name with a suffix", "cardx", 1},
		{"a component name as the variant", "card:flex-col", 1},
		{"a component class beside a typo", "card flx", 1},
		// The `layer` modifier on an import puts the whole file in that layer, as Tailwind's wrapper does.
		{"a class from an import under layer(components)", "imported-card", 0},
		{"a class from a plain import inside it", "deeper-card", 0},
		{"a class from an import under layer(base)", "imported-base-card", 1},
		{"a components block inside a layer(base) import", "base-wrapped-card", 1},
		{"a class from an import under a bare layer", "imported-anonymous-card", 1},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectUnknownClasses(test, runComponentFixture(test, testCase.className, &options), testCase.count)
		})
	}
}

// TestComponentClassesTakeTheThemePrefix pins the prefix half of upstream's pattern: under a theme
// prefix a component class must carry it, `tw:card`, and the bare name is unknown.
func TestComponentClassesTakeTheThemePrefix(test *testing.T) {
	test.Parallel()
	options := NoUnknownClassesOptions{DetectComponentClasses: true}
	root := `@import "tailwindcss";

@theme prefix(tw) {
    --frobnicate-small: 2px;
}

@import "./components.css";
`
	cases := []struct {
		className string
		count     int
	}{
		{"tw:card", 0},
		{"tw:hover:card", 0},
		{"card", 1},
	}
	for _, testCase := range cases {
		test.Run(testCase.className, func(test *testing.T) {
			test.Parallel()
			source := `const element = <div className="` + testCase.className + `" />;`
			result := runUnknownFixtureWithFiles(test, "Component.tsx",
				componentFixtureFiles("Component.tsx", source, root), &options)
			expectUnknownClasses(test, result, testCase.count)
		})
	}
}
