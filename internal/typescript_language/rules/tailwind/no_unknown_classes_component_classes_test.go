package tailwind

import (
	"testing"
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

// componentFixtureFiles is the project: the fixture root importing the components stylesheet, and
// the outside stylesheet beside them.
func componentFixtureFiles(fileName string, source string, root string) map[string]string {
	return map[string]string{
		fileName:                       source,
		unknownFixtureStylesheetPath:   root,
		componentFixtureStylesheetPath: componentFixtureStylesheet,
		componentOutsideStylesheetPath: componentOutsideStylesheet,
	}
}

// componentFixtureRoot is the fixture root stylesheet with the components stylesheet imported.
const componentFixtureRoot = unknownFixtureStylesheet + "\n\n@import \"./components.css\";\n"

func runComponentFixture(test *testing.T, className string, options *NoUnknownClassesOptions) int {
	test.Helper()
	source := `const element = <div className="` + className + `" />;`
	result := runUnknownFixtureWithFiles(test, "Component.tsx",
		componentFixtureFiles("Component.tsx", source, componentFixtureRoot), options)
	return len(result.Diagnostics)
}

// TestComponentClassesAreUnknownWithoutTheOption is the baseline: the option is off by default, as
// upstream has it, and with it off a component class is reported like any other class Tailwind does
// not define. Without this, the silent cases below could pass on a rule that never reports them.
func TestComponentClassesAreUnknownWithoutTheOption(test *testing.T) {
	test.Parallel()
	for _, className := range []string{"card", "hover:card"} {
		test.Run(className, func(test *testing.T) {
			test.Parallel()
			if count := runComponentFixture(test, className, nil); count != 1 {
				test.Errorf("with no options, %q should be reported once, got %d findings", className, count)
			}
			off := NoUnknownClassesOptions{DetectComponentClasses: false}
			if count := runComponentFixture(test, className, &off); count != 1 {
				test.Errorf("with the option off, %q should be reported once, got %d findings", className, count)
			}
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
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if count := runComponentFixture(test, testCase.className, &options); count != testCase.count {
				test.Errorf("%q: want %d findings, got %d", testCase.className, testCase.count, count)
			}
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
			if len(result.Diagnostics) != testCase.count {
				test.Errorf("%q: want %d findings, got %d", testCase.className, testCase.count,
					len(result.Diagnostics))
			}
		})
	}
}
