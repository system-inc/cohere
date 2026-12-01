// An external test package is a package of its own, all test files, judged by the folder it sits in though its import
// path ends in formatoptions_test. Its folder holds formatoptions' own files in this build, so the folder's one finding
// is formatoptions.go's and this package reports none (#zmryat5).
package formatoptions_test

import (
	"testing"

	"flagged/formatoptions"
)

func TestTabs(test *testing.T) {
	test.Parallel()
	if formatoptions.Tabs {
		test.Fatal("Tabs changed")
	}
}
