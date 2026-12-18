package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A framework file pattern and the route contract's `app` folder are read from the project root (#cqzwpnc). Planted
// above the root, `/app/` names only where the checkout sits: an ordinary file there is judged as under a plain root,
// and a page inside the root's own app folder is still the framework's.
func TestConsistencyNoAbbreviatedIdentifierJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	options := rule.Configured(
		ConsistencyNoAbbreviatedIdentifierOptions{FrameworkParameterFilePatterns: []string{"/app/"}},
	)
	for _, projectRoot := range []string{"/work/project", "/work/app/project"} {
		test.Run(strings.ReplaceAll(strings.Trim(projectRoot, "/"), "/", "-"), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunUnderRoot(test, ConsistencyNoAbbreviatedIdentifier,
				projectRoot, projectRoot+"/source/Thing.tsx",
				"export function readThing({ params }) {\n    return params;\n}\n", options), "abbreviatedIdentifier")
			rule_testing.ExpectClean(test, rule_testing.RunUnderRoot(test, ConsistencyNoAbbreviatedIdentifier,
				projectRoot, projectRoot+"/app/blog/page.tsx",
				"export default function Page({ params }) {\n    return params;\n}\n", options))
			rule_testing.ExpectFindings(test, rule_testing.RunUnderRoot(test, ConsistencyNoAbbreviatedIdentifier,
				projectRoot, projectRoot+"/source/page.tsx", "export const dynamicParams = true;\n",
				rule.Given[ConsistencyNoAbbreviatedIdentifierOptions]{}), "abbreviatedSuffix")
			rule_testing.ExpectClean(test, rule_testing.RunUnderRoot(test, ConsistencyNoAbbreviatedIdentifier,
				projectRoot, projectRoot+"/app/page.tsx", "export const dynamicParams = true;\n",
				rule.Given[ConsistencyNoAbbreviatedIdentifierOptions]{}))
		})
	}
}
