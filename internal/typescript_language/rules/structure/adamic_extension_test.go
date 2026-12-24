package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A hook file named in Adamic is named by the same rule as a `.ts` one: `User.a` lacks the Request
// suffix and `UserRequest.a` has it (#kwt1htp).
func TestNetworkRequireHookRequestSuffixNamesAnAdamicFileAsTypeScript(test *testing.T) {
	test.Parallel()
	source := requestSuffixDeclarations +
		"export function useUser() {\n    return networkService.useGraphQlQuery(gqlDocument);\n}\n"
	for _, fileName := range []string{plainNamedFile, requestSuffixFile} {
		rule_testing.ExpectSameFindings(test,
			rule_testing.Run(test, NetworkRequireHookRequestSuffix, fileName, source),
			rule_testing.Run(test, NetworkRequireHookRequestSuffix, strings.TrimSuffix(fileName, ".ts")+".a", source))
	}
}

// An Adamic `ButtonTheme.a` is a theme file as `ButtonTheme.ts` is, so its values bound a component's
// props the same way (#kwt1htp).
func TestBoundaryNoProjectThemeValueReadsAnAdamicThemeFile(test *testing.T) {
	test.Parallel()
	source := importButtons + "export const a = <Button variant=\"Emphasized\" />;\n"
	button := strings.TrimSuffix(themeFilePath, "ButtonTheme.ts") + "Button.tsx"
	adamic := buttonLibrary(map[string]string{
		strings.TrimSuffix(themeFilePath, ".ts") + ".a": buttonThemeSource,
		libraryFilePath: source,
	})
	delete(adamic, themeFilePath)
	adamic[button] = strings.Replace(adamic[button], "./ButtonTheme", "./ButtonTheme.a", 1)
	typeScript := rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue,
		buttonLibrary(map[string]string{libraryFilePath: source}), libraryFilePath)
	rule_testing.ExpectSameFindings(test, typeScript,
		rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, adamic, libraryFilePath))
}
