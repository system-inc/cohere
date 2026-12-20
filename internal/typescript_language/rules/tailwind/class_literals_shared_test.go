package tailwind

import (
	"reflect"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Thirteen rules read class surfaces through ClassLiteralSurfaces.ReaderFor, and the saving is only worth
// having if sharing never changes a reading. These pin the three things that could: rules with the
// same settings must share one reader per file, rules with different settings must never share one,
// and a remembered reading must be the reading a fresh reader would make.

// sharedReaderSource puts a class string on every surface and in every value position the reader
// enters, plus a `tw` attribute that only a reader configured for it should see.
const sharedReaderSource = "const className = (open ? 'flex flex' : 'hidden') as const;\n" +
	"const merged = cn('p-2', open && 'gap-2', ['m-1', size ?? 'm-2'], `px-${size} py-1`);\n" +
	"const element = <div tw=\"text-left text-left\" className={`flex ${open ? ' rotate-90 ' : ''}`} />;\n" +
	"const other = <span className=\"items-center\" title=\"not classes\" />;\n" +
	"const notClasses = 'flex flex';\n" +
	"const bare = /* tw */ `gap-2 gap-2`;\n"

func TestClassLiteralReaderIsSharedPerSettingsPerFile(test *testing.T) {
	test.Parallel()
	twSettings := TailwindClassLiteralOptions{Attributes: []LegacySelector{{Name: "tw"}}}.ClassLiteralSettings()

	cache := rule.NewFileCache()
	first := ClassLiteralSurfacesFor(DefaultClassLiteralSettings()).ReaderFor(cache, nil)
	second := DefaultClassLiteralSurfaces().ReaderFor(cache, nil)
	if first != second {
		test.Fatal("two rules with the same settings got two readers for one file, so each reads every node again")
	}
	if fills := cache.Fills()["tailwind.classValues:"+DefaultClassLiteralSettings().key()]; fills != 1 {
		test.Fatalf("the shared reader was built %d times for one file, want 1", fills)
	}
	if ClassLiteralSurfacesFor(twSettings).ReaderFor(cache, nil) == first {
		test.Fatal("rules reading different attributes shared a reader, so one reads the other's surfaces")
	}

	// Names that run together the same way are still different settings.
	attribute := func(name string) Selector { return Selector{Kind: SelectorKindAttribute, Name: name} }
	joined := ClassLiteralSettings{Selectors: []Selector{attribute("ab")}}
	split := ClassLiteralSettings{Selectors: []Selector{attribute("a"), attribute("b")}}
	moved := ClassLiteralSettings{Selectors: []Selector{attribute("a"), {Kind: SelectorKindCallee, Name: "b"}}}
	if joined.key() == split.key() || split.key() == moved.key() || joined.key() == moved.key() {
		test.Fatalf("distinct settings share a key: %q %q %q", joined.key(), split.key(), moved.key())
	}

	// A new file gets its own memo, and still the patterns compiled once for the run.
	nextFile := DefaultClassLiteralSurfaces().ReaderFor(rule.NewFileCache(), nil)
	if nextFile == first {
		test.Fatal("two files shared a memo, so a node pointer from one could answer for the other")
	}
	if nextFile.variables == nil || nextFile.variables != first.variables {
		test.Fatal("the variable patterns were compiled again for a second file")
	}
}

func TestSharedReadingAgreesWithAFreshOne(test *testing.T) {
	test.Parallel()
	fileName := tspath.NormalizePath("/Component.tsx")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName), PathKey: tspath.PathKey(fileName),
	}, sharedReaderSource, core.ScriptKindTSX)
	if sourceFile == nil {
		test.Fatal("could not parse the fixture")
	}

	twSettings := TailwindClassLiteralOptions{Attributes: []LegacySelector{{Name: "tw"}}}.ClassLiteralSettings()
	// A tag with a name, so a bare template is a surface and its reading goes through the memo.
	tagSettings := TailwindClassLiteralOptions{Tags: []LegacySelector{{Name: "tw"}}}.ClassLiteralSettings()

	// Both readers share one file's cache, as two rules configured differently would.
	cache := rule.NewFileCache()
	for _, settings := range []ClassLiteralSettings{DefaultClassLiteralSettings(), twSettings, tagSettings} {
		bound := ClassLiteralSurfacesFor(settings).ReaderFor(cache, nil)
		fresh := NewClassLiteralReader(settings)

		read := 0
		var walk func(node *ast.Node)
		walk = func(node *ast.Node) {
			// Twice through the bound reader, so the second answer comes from the memo.
			for range 2 {
				shared := bound.classValuesIn(node)
				if expected := fresh.classValuesIn(node); !reflect.DeepEqual(shared, expected) {
					test.Fatalf(
						"settings %s: a shared reading of %s differs from a fresh one:\n  shared: %+v\n  fresh:  %+v",
						settings.key(),
						node.Kind,
						shared,
						expected,
					)
				}
			}
			read += len(fresh.classValuesIn(node).literals)
			node.ForEachChild(func(child *ast.Node) bool {
				walk(child)
				return false
			})
		}
		walk(sourceFile.AsNode())

		// Proof the comparison saw class strings and the memo was used, not a vacuous agreement.
		if read == 0 || len(bound.values) == 0 {
			test.Fatalf("settings %s: read %d literals and remembered %d nodes; the fixture reached nothing",
				settings.key(), read, len(bound.values))
		}

		// A bare template is remembered exactly when a named tag makes it a surface.
		rememberedBare := false
		for node, values := range bound.values {
			if node.Kind == ast.KindNoSubstitutionTemplateLiteral && len(values.literals) > 0 {
				rememberedBare = true
			}
		}
		if wantBare := settings.key() == tagSettings.key(); rememberedBare != wantBare {
			test.Fatalf(
				"settings %s: remembered a bare template's reading %v, want %v",
				settings.key(),
				rememberedBare,
				wantBare,
			)
		}
	}
}
