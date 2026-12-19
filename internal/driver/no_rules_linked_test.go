package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

func TestARunOverNoLinkedRulesIsRefusedByName(test *testing.T) {
	test.Parallel()
	for _, catalog := range [][]rule.Entry{nil, {}} {
		refusal := refuseNoRulesLinked(catalog)
		if refusal == nil {
			test.Fatalf("an empty catalog of %d rules was not refused", len(catalog))
		}
		if !strings.Contains(refusal.Error(), "internal/typescript_language/every_rule") {
			test.Errorf("the refusal does not name the package to import: %v", refusal)
		}
	}
}

func TestARunOverOneLinkedRuleIsNotRefused(test *testing.T) {
	test.Parallel()
	if refusal := refuseNoRulesLinked([]rule.Entry{{}}); refusal != nil {
		test.Errorf("a catalog of one rule was refused: %v", refusal)
	}
}
