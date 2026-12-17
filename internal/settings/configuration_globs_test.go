package settings

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// globProbePaths are paths each glob form is asked about: a path built from each of the pattern's brace
// alternatives, as compiling it splits them, so a pattern meets at least one path it should match, and a fixed set
// of shapes from the trees cohere checks.
func globProbePaths(patterns []string) []string {
	paths := []string{
		"index.ts", "source/Thing.ts", "source/Thing.tsx", "source/Thing.test.ts", "source/deep/nested/Thing.ts",
		"app/page.tsx", "app/(group)/route/page.tsx", "modules/os/Os.ts", "libraries/structure/source/api/Fetch.ts",
		"source/api/graphql/generated/Types.generated.ts", "workers/email/Template.tsx", "types.d.ts",
		"scripts/build.cjs", "next.config.mjs", "node_modules/package/index.js", ".cache/x.json",
	}
	for _, pattern := range patterns {
		for _, alternative := range settings_file.CompileGlob(pattern) {
			concrete := strings.NewReplacer("**", "a/b", "*", "x", "?", "q").Replace(strings.Join(alternative, "/"))
			paths = append(paths, strings.Trim(concrete, "/"))
		}
	}
	return paths
}

/*
 * Every glob form the sets cohere carries use answers as Match does, through both readers.
 *
 * Resolve and ValidateSelectors read compiled patterns and paths split once. The matching underneath is
 * settings_file's, held to the uncompiled reference there, so the risk here is in the wiring: an index that names
 * the wrong override, an ignore pattern reported by the wrong name, a pattern compiled from the wrong list. Each
 * set is loaded as a project would extend it, and each path's ignore verdict and override match is compared with
 * what Match gives pattern by pattern.
 */
func TestCompiledGlobsAnswerAsMatchDid(test *testing.T) {
	test.Parallel()
	forms := 0
	names, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	for _, name := range names {
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`),
		})
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))

		patterns := append([]string{}, loaded.IgnorePatterns...)
		for _, override := range loaded.Overrides {
			patterns = append(patterns, override.Files...)
		}
		forms += len(patterns)

		for _, path := range globProbePaths(patterns) {
			wantIgnoredBy := ""
			for _, pattern := range loaded.IgnorePatterns {
				if settings_file.Match(pattern, path) {
					wantIgnoredBy = pattern
					break
				}
			}
			resolved := loaded.Resolve(filepath.Join(directory, path))
			if resolved.Ignored != (wantIgnoredBy != "") || resolved.IgnoredBy != wantIgnoredBy {
				test.Errorf(
					"%s: %q resolved ignored=%v by %q, want by %q",
					name,
					path,
					resolved.Ignored,
					resolved.IgnoredBy,
					wantIgnoredBy,
				)
			}
			if resolved.Ignored {
				continue
			}

			var want []string
			for index, override := range loaded.Overrides {
				for _, pattern := range override.Files {
					if settings_file.Match(pattern, path) {
						want = append(want, strconv.Itoa(index))
						break
					}
				}
			}
			var got []string
			globs := loaded.globs()
			segments := settings_file.SplitPath(path)
			for index, files := range globs.overrides {
				if settings_file.MatchesAnyGlob(files, segments) {
					got = append(got, strconv.Itoa(index))
				}
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				test.Errorf("%s: %q matched overrides %v, want %v", name, path, got, want)
			}
		}
	}
	// The control: the sets carry glob forms at all, so the loop above compared something.
	if forms == 0 {
		test.Fatal("no set carries an ignore pattern or an override, so nothing was compared")
	}
}
