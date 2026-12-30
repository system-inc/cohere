package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// cohere:system-inc/structure carries what every Structure project shares, so a project's own settings file
// holds only its ignores and overrides (#cwtg6pj). These read the real embedded set through a project that
// extends it, both ways: the set's defaults arrive, and a project's own value replaces the set's.

// structureBoundaryOptions is the option element the set gives nexus/boundary-no-project-import, compacted: the
// Structure library may import, from the project, only the project's module root, its theme names module (the
// lists of theme names each project extends), its generated ops pages (the pages its app/ops route tree mounts),
// its package.json and the theme stylesheet.
const structureBoundaryOptions = `{"libraryDirectory":"/libraries/structure/",` +
	`"allowed":["@project/Project","@project/ProjectThemeNames","@project/ProjectOpsPages.generated",` +
	`"@project/package.json",` +
	`"@project/source/theme/styles/theme.css","@project/app/_theme/styles/theme.css"]}`

// structureTailwindSettings is the set's settings["better-tailwindcss"], compacted: the block every Structure
// project wrote in its own file before the set carried it, with detectComponentClasses beside its entry point, and
// the themes whose object values are class strings (#mxnq3ma).
const structureTailwindSettings = `{"entryPoint":["./source/theme/styles/theme.css","./app/_theme/styles/theme.css"],` +
	`"detectComponentClasses":true,` +
	`"attributes":["class","className",["class",[{"match":"strings"}]],["className",[{"match":"strings"}]]],` +
	`"callees":[["mergeClassNames",[{"match":"strings"}]],["createVariantClassNames",[{"match":"strings"}]]],` +
	`"variables":[[".*[Cc]lassName$",[{"match":"strings"}]],[".*[Cc]lassNames$",[{"match":"strings"}]]],` +
	`"themes":[{"declaredType":".*ThemeInterface$","name":".*Theme$"}]}`

// structureOptionalWideningOptions is the option element the set gives adamic/no-optional-widening, compacted:
// @types/react's FunctionComponent.propTypes and displayName, and the status React writes on a promise it tracks, at
// the version Structure installs (#7eb8tyg, #84516d5).
const structureOptionalWideningOptions = `{"uncheckedMembers":[` +
	`{"package":"@types/react","version":"19.3.4","declaration":"React.FunctionComponent.propTypes"},` +
	`{"package":"@types/react","version":"19.3.4","declaration":"React.FunctionComponent.displayName"},` +
	`{"package":"@types/react","version":"19.3.4","declaration":"React.UntrackedReactPromise.status"}]}`

// The set names @types/react's propTypes to adamic/no-optional-widening by declaration and version (#7eb8tyg), so
// the library's files and the project's own get the rule at error with the same option.
func TestStructureLeavesPropertyTypesToNoOptionalWideningByDeclaration(test *testing.T) {
	test.Parallel()
	loaded, directory := loadStructureProject(test, `{"extends": "cohere:system-inc/structure"}`)
	for _, file := range []string{
		"libraries/structure/source/components/notifications/Notification.tsx",
		"app/_layout/providers/Providers.tsx",
	} {
		resolved := loaded.Resolve(filepath.Join(directory, file))
		status, setting := resolved.StatusOf("adamic/no-optional-widening")
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("adamic/no-optional-widening is status %d at severity %v on %s, want enabled at error from "+
				"the set", status, setting.Severity, file)
			continue
		}
		elements := resolved.RawOptionsFor("adamic/no-optional-widening")
		if len(elements) != 1 || compactJson(elements[0]) != structureOptionalWideningOptions {
			test.Errorf("adamic/no-optional-widening's options on %s are %s, want the set's %s", file, elements,
				structureOptionalWideningOptions)
		}
	}
}

// loadStructureProject loads a project whose own file is contents, beside nothing else, through the real set.
func loadStructureProject(test *testing.T, contents string) (*Configuration, string) {
	test.Helper()
	directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(contents)})
	return loadOrFail(test, filepath.Join(directory, "Cohere.ts")), directory
}

func TestStructureGuardsItsLibraryAndCollectionsByDefault(test *testing.T) {
	test.Parallel()
	loaded, directory := loadStructureProject(test, `{"extends": "cohere:system-inc/structure"}`)
	structureFile := loaded.Resolve(filepath.Join(directory, "libraries/structure/source/services/Thing.ts"))

	for _, name := range []string{"nexus/boundary-no-project-import", "nexus/correctness-no-write-only-collection"} {
		status, setting := structureFile.StatusOf(name)
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("%s is status %d at severity %v, want enabled at error from the set", name, status,
				setting.Severity)
		}
	}
	elements := structureFile.RawOptionsFor("nexus/boundary-no-project-import")
	if len(elements) != 1 {
		test.Fatalf("nexus/boundary-no-project-import has %d option elements, want the set's one", len(elements))
	}
	if got := compactJson(elements[0]); got != structureBoundaryOptions {
		test.Errorf("nexus/boundary-no-project-import's options are\n  %s\nwant the set's\n  %s", got,
			structureBoundaryOptions)
	}
}

// A project that guards a different list names it under `departures`, as any departure inside our tiers
// does, and its list replaces the set's whole rather than adding to it.
func TestAProjectsOwnAllowedListReplacesTheStructureSets(test *testing.T) {
	test.Parallel()
	const own = `{"libraryDirectory":"/libraries/structure/","allowed":["@project/ProjectSettings"]}`
	loaded, directory := loadStructureProject(test, `{
		"extends": "cohere:system-inc/structure",
		"departures": {"nexus/boundary-no-project-import": "This project's library still reads ProjectSettings."},
		"rules": {"nexus/boundary-no-project-import": ["error", `+own+`]}
	}`)
	elements := loaded.Resolve(filepath.Join(directory, "libraries/structure/source/services/Thing.ts")).
		RawOptionsFor("nexus/boundary-no-project-import")
	if len(elements) != 1 || compactJson(elements[0]) != own {
		test.Errorf("nexus/boundary-no-project-import's options are %s, want the project's own %s",
			elements, own)
	}

	unreasoned := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{
		"extends": "cohere:system-inc/structure",
		"rules": {"nexus/boundary-no-project-import": ["error", ` + own + `]}
	}`)})
	refusedWith(test, filepath.Join(unreasoned, "Cohere.ts"), "differently from the file it extends")
}

func TestStructureCarriesTheTailwindSettingsAProjectMayReplace(test *testing.T) {
	test.Parallel()
	inherited, _ := loadStructureProject(test, `{"extends": "cohere:system-inc/structure"}`)
	if got := compactJson(inherited.Settings["better-tailwindcss"]); got != structureTailwindSettings {
		test.Errorf("settings[\"better-tailwindcss\"] is\n  %s\nwant the set's\n  %s", got, structureTailwindSettings)
	}

	const own = `{"entryPoint":"./libraries/structure/source/theme/styles/global.css"}`
	replaced, _ := loadStructureProject(test, `{
		"extends": "cohere:system-inc/structure",
		"settings": {"better-tailwindcss": `+own+`}
	}`)
	if got := compactJson(replaced.Settings["better-tailwindcss"]); got != own {
		test.Errorf("settings[\"better-tailwindcss\"] is %s, want the project's own block whole, %s", got, own)
	}
}
