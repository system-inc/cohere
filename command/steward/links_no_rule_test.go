package main

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/integrate_copy_paths"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// stewardUnlinked are the packages steward's build must not link: package rule, the helper every TypeScript rule
// shares, and the rules and the registry built on it. Linking any of them makes a change to a rule a change to
// steward's binary, and with it to steward's test binary, so every shard of steward's tests reruns for a change that
// touches nothing steward does (#409q5yq). steward reads the settings file through settings_file, which reaches none.
// Nor does it link the sets cohere carries: it reads one chain in process, cohere's own Cohere.ts, which extends no
// set, and installs none (carried_sets), so an edit to a set reruns none of steward's tests (#fhsb5ay).
var stewardUnlinked = []string{
	"github.com/system-inc/cohere/internal/settings/sets",
	"github.com/system-inc/cohere/internal/typescript_language/rule",
	"github.com/system-inc/cohere/internal/typescript_language/rules",
	"github.com/system-inc/cohere/internal/typescript_language/registry",
}

func TestStewardsBuildLinksNoRulePackageAndNoSet(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	// go list reads what the build reads in its own process, which Go's test cache never sees; build_inputs records
	// it, so an import added to steward's build reruns this test.
	listed := build_inputs.Listing(test, root, []string{"ImportPath"}, integrate_copy_paths.Built)
	// The control: the listing holds the package steward reads its settings through, so an empty or truncated listing
	// fails here rather than passing with nothing compared.
	readsSettings := false
	for _, each := range listed {
		if each.ImportPath == "github.com/system-inc/cohere/internal/settings/settings_file" {
			readsSettings = true
		}
		for _, unlinked := range stewardUnlinked {
			if each.ImportPath == unlinked || strings.HasPrefix(each.ImportPath, unlinked+"/") {
				test.Errorf("steward's build links %s, so a change to it reruns every shard of steward's tests: "+
					"reach what steward needs through a package that imports none of %s", each.ImportPath,
					strings.Join(stewardUnlinked, ", "))
			}
		}
	}
	if !readsSettings {
		test.Fatalf("steward's build, as listed, holds no settings_file among its %d packages, so this test "+
			"compared nothing it knows", len(listed))
	}
}
