package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The folder flags read the path from the project root (#cqzwpnc): a checkout under a folder named like one of
// Structure's sets none of them for an ordinary file, as a plain root sets none, and the library's own file inside the
// root sets its flag under either. The extension and base-name flags read the whole name, so a file outside the root
// is still a React file.
func TestFileContextReadsFoldersFromTheProjectRoot(test *testing.T) {
	test.Parallel()

	for _, projectRoot := range []string{
		"/work/project",
		"/work/source/services/network/project",
		"/work/libraries/structure/project",
		"/work/services/local-storage/LocalStorageService.ts/project",
		"/work/components/navigation/Link.tsx/project",
	} {
		ordinary := projectRoot + "/source/pages/Thing.tsx"
		context := FileContextFor(ordinary, rule.PathFromRoot(projectRoot, ordinary))
		if context.IsNetworkServiceFile || context.IsInLibrariesStructure || context.IsLocalStorageServiceFile ||
			context.IsLinkComponentFile || context.IsHorizontalRuleComponentFile {
			test.Errorf("an ordinary file under %s read as one of Structure's own: %+v", projectRoot, context)
		}
		if !context.IsReactFile {
			test.Errorf("an ordinary .tsx file under %s read as no React file", projectRoot)
		}
		library := projectRoot + "/libraries/structure/source/services/network/NetworkService.ts"
		if context := FileContextFor(library, rule.PathFromRoot(projectRoot, library)); !context.IsNetworkServiceFile ||
			!context.IsInLibrariesStructure {
			test.Errorf("the NetworkService file under %s read as %+v", projectRoot, context)
		}
	}

	outside := "/work/shared/Thing.tsx"
	if context := FileContextFor(outside, rule.PathFromRoot("/work/project", outside)); !context.IsReactFile {
		test.Errorf("a .tsx file outside the root read as no React file: %+v", context)
	}
}
