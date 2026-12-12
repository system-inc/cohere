package program_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/schema"
)

// cohereSettingsConfiguration is a project whose program holds its root Cohere.ts, as a bare tsconfig's does.
const cohereSettingsConfiguration = `{"compilerOptions":{"strict":true,"module":"esnext",` +
	`"moduleResolution":"bundler","target":"es2022","skipLibCheck":false,"noEmit":true},"include":["*.ts"]}`

// cohereSettings is a Cohere.ts that sets rules, the way a project's does.
func cohereSettings(specifier string, rules string) string {
	return fmt.Sprintf("import type { CohereConfigurationInterface } from %q;\n\n"+
		"export default { rules: { %s } } satisfies CohereConfigurationInterface;\n", specifier, rules)
}

// cohereFallbacks is the fallback the driver hands every build: the declaration this binary carries.
func cohereFallbacks() []program.FallbackModule {
	return []program.FallbackModule{
		{Specifier: schema.ConfigurationModule, Declaration: schema.ConfigurationDeclaration},
	}
}

// settingsDiagnostics builds the project in directory with fallbacks and returns the codes of the type diagnostics
// reported in its Cohere.ts.
func settingsDiagnostics(test *testing.T, directory string, fallbacks []program.FallbackModule) []int32 {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		FallbackModules:       fallbacks,
	})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	var codes []int32
	for _, diagnostic := range graph.AllDiagnostics(context.Background()) {
		if file := diagnostic.File(); file != nil && filepath.Base(file.FileName().AsString()) == "Cohere.ts" {
			codes = append(codes, diagnostic.Code())
		}
	}
	return codes
}

// A project with no node_modules type-checks its Cohere.ts against the declaration the binary carries: a valid file
// reads clean, and a misspelled rule key is an error where it is typed. Without the fallback the same file fails
// only on the import, TS2307, so the clean read is the fallback's.
func TestCohereSettingsCheckAgainstTheCarriedDeclarationWithNoPackage(test *testing.T) {
	test.Parallel()
	valid := writeProject(test, map[string]string{
		"tsconfig.json": cohereSettingsConfiguration,
		"Cohere.ts":     cohereSettings(schema.ConfigurationModule, `'no-debugger': 'Off'`),
	})
	if codes := settingsDiagnostics(test, valid, cohereFallbacks()); len(codes) != 0 {
		test.Errorf("a valid Cohere.ts with no package installed reports %v, want nothing", codes)
	}
	if codes := settingsDiagnostics(test, valid, nil); !slices.Contains(codes, 2307) {
		test.Errorf("without the fallback the import reports %v, want TS2307, so the clean read above proves "+
			"nothing", codes)
	}

	misspelled := writeProject(test, map[string]string{
		"tsconfig.json": cohereSettingsConfiguration,
		"Cohere.ts":     cohereSettings(schema.ConfigurationModule, `'no-debuger': 'Off'`),
	})
	codes := settingsDiagnostics(test, misspelled, cohereFallbacks())
	if len(codes) == 0 || slices.Contains(codes, 2307) {
		test.Errorf("a misspelled rule key reports %v, want a type error on the key and no TS2307", codes)
	}
}

// An installed package answers the import, and its declaration wins over the one the binary carries: a key only the
// installed declaration has reads clean, and one only the carried declaration has is an error.
func TestAnInstalledCohereDeclarationWinsOverTheCarriedOne(test *testing.T) {
	test.Parallel()
	installed := map[string]string{
		"tsconfig.json": cohereSettingsConfiguration,
		"node_modules/@system-inc/cohere/package.json": `{"name":"@system-inc/cohere","exports":` +
			`{"./CohereConfiguration":{"types":"./CohereConfiguration.d.ts"}}}`,
		"node_modules/@system-inc/cohere/CohereConfiguration.d.ts": "export interface CohereConfigurationInterface " +
			"{ rules?: { 'only-installed'?: 'Off' } }\n",
	}
	withInstalledKey := map[string]string{
		"Cohere.ts": cohereSettings(schema.ConfigurationModule, `'only-installed': 'Off'`),
	}
	withCarriedKey := map[string]string{"Cohere.ts": cohereSettings(schema.ConfigurationModule, `'no-debugger': 'Off'`)}
	cases := map[string]map[string]string{"installed key": withInstalledKey, "carried key": withCarriedKey}
	for name, files := range cases {
		for path, text := range installed {
			files[path] = text
		}
		codes := settingsDiagnostics(test, writeProject(test, files), cohereFallbacks())
		switch {
		case name == "installed key" && len(codes) != 0:
			test.Errorf("a key the installed declaration has reports %v, want nothing: the carried one won", codes)
		case name == "carried key" && len(codes) == 0:
			test.Error("a key only the carried declaration has reads clean, so the carried one won over the package")
		}
	}
}

// A fallback answers its one specifier, matched exactly: another subpath of the same package fails as it would with
// no fallback at all.
func TestAFallbackAnswersOnlyItsOwnSpecifier(test *testing.T) {
	test.Parallel()
	other := writeProject(test, map[string]string{
		"tsconfig.json": cohereSettingsConfiguration,
		"Cohere.ts":     cohereSettings("@system-inc/cohere/Other", `'no-debugger': 'Off'`),
	})
	with, without := settingsDiagnostics(test, other, cohereFallbacks()), settingsDiagnostics(test, other, nil)
	if !slices.Contains(with, 2307) || !slices.Equal(with, without) {
		test.Errorf("another subpath reports %v with the fallback and %v without, want the same TS2307", with, without)
	}
}
