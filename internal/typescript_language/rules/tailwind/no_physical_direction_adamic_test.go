package tailwind

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// An Adamic `.a` file's class strings are checked as a `.ts` file's are (#kwt1htp).
func TestNoPhysicalDirectionChecksAnAdamicFileAsTypeScript(test *testing.T) {
	test.Parallel()
	source := "declare function cn(...classNames: string[]): string;\nexport const merged = cn('flex ml-4');\n"
	control := runPhysicalDirection(test, "source/components/Thing.ts", source,
		rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind)
	// The control has to report, or the two runs agree on nothing and prove nothing.
	rule_testing.ExpectFindings(test, control, "useLogicalClass")
	rule_testing.ExpectSameFindings(test, control, runPhysicalDirection(test, "source/components/Thing.a", source,
		rule.Given[NoPhysicalDirectionOptions]{}, physicalDirectionWithTailwind))
}
