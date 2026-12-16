package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// cohere:system-inc/base carries what every Base project shares, so a Base project keeps no settings file of its
// own for them (#x3bd9ce, #fkft63y). These read the real embedded set through a project that extends it.

// baseBoundaryOptions is the option element the set gives nexus/boundary-no-project-import, compacted: Base,
// vendored where its TypeScript.jsonc fixes it, may import from the project only the project's module root.
const baseBoundaryOptions = `{"libraryDirectory":"/libraries/base/","allowed":["@project/Project"]}`

// baseAliasOptions is the option element the set gives nexus/import-require-path-alias, compacted: the aliases come
// from the project's tsconfig `paths`, which Base's TypeScript.jsonc declares (@base, @nexus, @project,
// @nexus-project), so no Base project writes the table by hand.
const baseAliasOptions = `{"aliasesFromTsconfigPaths":true}`

// loadBaseProject loads a project whose own file is contents, beside nothing else, through the real set.
func loadBaseProject(test *testing.T, contents string) (*Configuration, string) {
	test.Helper()
	directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(contents)})
	return loadOrFail(test, filepath.Join(directory, "Cohere.ts")), directory
}

func TestBaseGuardsItsLibraryAndReadsAliasesFromTsconfigByDefault(test *testing.T) {
	test.Parallel()
	loaded, directory := loadBaseProject(test, `{"extends": "cohere:system-inc/base"}`)

	for _, check := range []struct {
		file    string
		rule    string
		options string
	}{
		{"libraries/base/source/foundation/module/BaseModule.ts", "nexus/boundary-no-project-import",
			baseBoundaryOptions},
		{"source/modules/commerce/CommerceModule.ts", "nexus/import-require-path-alias", baseAliasOptions},
	} {
		resolved := loaded.Resolve(filepath.Join(directory, check.file))
		status, setting := resolved.StatusOf(check.rule)
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("%s is status %d at severity %v on %s, want enabled at error from the set", check.rule,
				status, setting.Severity, check.file)
			continue
		}
		elements := resolved.RawOptionsFor(check.rule)
		if len(elements) != 1 || compactJson(elements[0]) != check.options {
			test.Errorf("%s's options are %s, want the set's %s", check.rule, elements, check.options)
		}
	}
}

// Base's layering and its command line's two import bans guard Base's own vendored source, so the set holds them
// for every Base project, each on Base's files alone and on nothing of the project's.
func TestBaseHoldsItsLayersAndItsCommandLinesImportBans(test *testing.T) {
	test.Parallel()
	loaded, directory := loadBaseProject(test, `{"extends": "cohere:system-inc/base"}`)

	for _, check := range []struct {
		file    string
		rule    string
		holding string
	}{
		{"libraries/base/source/foundation/module/BaseModule.ts", "boundaries/dependencies",
			`"pattern":"libraries/base/source/foundation/**"`},
		{"libraries/base/command-line/commands/CleanCommand.ts", "no-restricted-imports",
			`"name":"@base/source/foundation/base/BaseMetadata"`},
		{"libraries/base/command-line/commands/CleanCommand.test.ts", "no-restricted-imports",
			`"group":["**/startup/*","**/startup/**"]`},
	} {
		resolved := loaded.Resolve(filepath.Join(directory, check.file))
		status, setting := resolved.StatusOf(check.rule)
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("%s is status %d at severity %v on %s, want enabled at error from the set", check.rule,
				status, setting.Severity, check.file)
			continue
		}
		elements := resolved.RawOptionsFor(check.rule)
		if len(elements) != 1 || !strings.Contains(compactJson(elements[0]), check.holding) {
			test.Errorf("%s's options on %s are %s, want them to hold %s", check.rule, check.file, elements,
				check.holding)
		}
	}

	// The project's own code is the project's: none of Base's policies reaches it.
	project := loaded.Resolve(filepath.Join(directory, "source/modules/commerce/CommerceModule.ts"))
	for _, rule := range []string{"boundaries/dependencies", "no-restricted-imports"} {
		if project.Enabled(rule) {
			test.Errorf("%s runs on the project's own source, want it on Base's files alone", rule)
		}
	}
}

// baseNominalClassOptions is the option element the set gives adamic/nominal-class, compacted: drizzle-orm's two
// on() declarations, whose columns Base's generated schemas hand over at their own type arguments (#48t0sas), at
// the version Base installs (#7eb8tyg), its getTableName, which reads only a table's name, and its primaryKey, which
// reads only its columns' names, one entry for mysql-core's and sqlite-core's alike (#ehd1mzc).
const baseNominalClassOptions = `{"uncheckedCalls":[` +
	`{"package":"drizzle-orm","version":"0.45.4","declaration":"IndexBuilderOn.on"},` +
	`{"package":"drizzle-orm","version":"0.45.4","declaration":"UniqueOnConstraintBuilder.on"},` +
	`{"package":"drizzle-orm","version":"0.45.4","declaration":"getTableName"},` +
	`{"package":"drizzle-orm","version":"0.45.4","declaration":"primaryKey"}]}`

// Base's generator writes each database's drizzle schema to databases/<folder>/<Identifier>Schema.generated.ts, and
// drizzle-orm types the columns its index builders take at their widest type arguments, so the set names those
// builders' on() to adamic/nominal-class (#48t0sas). The option names declarations, not paths, so every file gets
// the rule at error with the same option: the generated schemas, the files beside them, and the project's own code.
func TestBaseLeavesDrizzlesOnArgumentsToNominalClassByDeclaration(test *testing.T) {
	test.Parallel()
	loaded, directory := loadBaseProject(test, `{"extends": "cohere:system-inc/base"}`)
	for _, file := range []string{
		"databases/phi-planetscale/PhiPlanetScaleSchema.generated.ts",
		"workers/chat/databases/chat-storage/ChatStorageSchema.generated.ts",
		"databases/phi-planetscale/PhiPlanetScaleDrizzleConfiguration.generated.ts",
		"source/modules/commerce/entities/CommerceOrder.ts",
	} {
		resolved := loaded.Resolve(filepath.Join(directory, file))
		status, setting := resolved.StatusOf("adamic/nominal-class")
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("adamic/nominal-class is status %d at severity %v on %s, want enabled at error from the set",
				status, setting.Severity, file)
			continue
		}
		elements := resolved.RawOptionsFor("adamic/nominal-class")
		if len(elements) != 1 || compactJson(elements[0]) != baseNominalClassOptions {
			test.Errorf("adamic/nominal-class's options on %s are %s, want the set's %s", file, elements,
				baseNominalClassOptions)
		}
	}
}

// baseOptionalWideningOptions is the option element the set gives adamic/no-optional-widening, compacted: drizzle-orm's
// SQLWrapper.shouldOmitSQLParens and @types/react's FunctionComponent.propTypes and displayName, each at the version
// Base installs (#7eb8tyg).
const baseOptionalWideningOptions = `{"uncheckedMembers":[` +
	`{"package":"drizzle-orm","version":"0.45.4","declaration":"SQLWrapper.shouldOmitSQLParens"},` +
	`{"package":"@types/react","version":"19.3.4","declaration":"React.FunctionComponent.propTypes"},` +
	`{"package":"@types/react","version":"19.3.4","declaration":"React.FunctionComponent.displayName"}]}`

// The set names the two third-party members adamic/no-optional-widening leaves alone by declaration and version
// (#7eb8tyg), so every file of a Base project gets the rule at error with the same option.
func TestBaseLeavesTwoThirdPartyMembersToNoOptionalWideningByDeclaration(test *testing.T) {
	test.Parallel()
	loaded, directory := loadBaseProject(test, `{"extends": "cohere:system-inc/base"}`)
	for _, file := range []string{
		"libraries/base/source/modules/database/drizzle/DrizzleAdapterBase.ts",
		"workers/email/source/EmailTemplateSettings.tsx",
		"source/modules/commerce/entities/CommerceOrder.ts",
	} {
		resolved := loaded.Resolve(filepath.Join(directory, file))
		status, setting := resolved.StatusOf("adamic/no-optional-widening")
		if status != StatusEnabled || setting.Severity != SeverityError {
			test.Errorf("adamic/no-optional-widening is status %d at severity %v on %s, want enabled at error from "+
				"the set", status, setting.Severity, file)
			continue
		}
		elements := resolved.RawOptionsFor("adamic/no-optional-widening")
		if len(elements) != 1 || compactJson(elements[0]) != baseOptionalWideningOptions {
			test.Errorf("adamic/no-optional-widening's options on %s are %s, want the set's %s", file, elements,
				baseOptionalWideningOptions)
		}
	}
}

// api-phi-health wrote its own alias table before the set carried one. A project that keeps a table of its own
// names it under `departures`, as any departure inside our tiers does, and an unreasoned one is refused, so a
// project bumping to the release that carries the set's line drops its table or says why it differs.
func TestABaseProjectsOwnAliasTableIsADeparture(test *testing.T) {
	test.Parallel()
	const own = `{"aliases":[{"directory":"libraries/base","alias":"@base"}]}`
	unreasoned := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{
		"extends": "cohere:system-inc/base",
		"rules": {"nexus/import-require-path-alias": ["error", ` + own + `]}
	}`)})
	refusedWith(test, filepath.Join(unreasoned, "Cohere.ts"), "differently from the file it extends")
}
