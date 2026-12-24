package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// An Adamic `ButtonTheme.a` is a theme file as `ButtonTheme.ts` is, so its values bound a component's
// props the same way (#kwt1htp).
func TestBoundaryNoProjectThemeValueReadsAnAdamicThemeFile(test *testing.T) {
	test.Parallel()
	source := "export const a = <Button variant=\"Emphasized\" />;\n"
	rule_testing.ExpectSameFindings(test,
		rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, map[string]string{
			themeFilePath:   buttonThemeSource,
			libraryFilePath: source,
		}, libraryFilePath),
		rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, map[string]string{
			strings.TrimSuffix(themeFilePath, ".ts") + ".a": buttonThemeSource,
			libraryFilePath: source,
		}, libraryFilePath))
}
