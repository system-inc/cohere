package main

import (
	"slices"
	"strings"
	"testing"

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

// stewardUnlinkedFormatter is the formatter and the package every printer is written with, which steward's build must
// not link, the gates below them apart (tree_tests). steward asks only which kinds of file cohere formats, and
// formatted_extensions answers that with no printer, so a change to one reruns none of steward's tests (#qkw99sf).
var stewardUnlinkedFormatter = []string{
	"github.com/system-inc/cohere/internal/format/native",
	"github.com/system-inc/cohere/internal/format/printing",
}

// stewardUnlinkedGuards is the guards' own package, which steward's build must not link either, those below it apart.
// steward's tests build steward and record the folder of every package it is built from (build_inputs.Record), and a
// folder's stat moves with any file added to it. So with the guards linked, a test file added among them, about nine in
// four days, reran every shard of steward's tests, 1,100 CPU seconds, for nothing steward does (#hym6h87).
const stewardUnlinkedGuards = "github.com/system-inc/cohere/internal/testing/guard"

func TestStewardsBuildLinksNoRuleNoSetNoPrinterAndNoGuard(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	// go list reads what the build reads in its own process, which Go's test cache never sees; build_inputs records
	// it, so an import added to steward's build reruns this test.
	listed := build_inputs.Listing(test, root, []string{"ImportPath"}, "./command/steward")
	// The control: the listing holds the package steward reads its settings through, so an empty or truncated listing
	// fails here rather than passing with nothing compared.
	readsSettings := false
	for _, each := range listed {
		if each.ImportPath == "github.com/system-inc/cohere/internal/settings/settings_file" {
			readsSettings = true
		}
		if each.ImportPath == stewardUnlinkedGuards {
			test.Errorf("steward's build links %s, so a test file added there reruns every shard of steward's tests: "+
				"reach what steward needs through a package of its own, as guard_overlay is", each.ImportPath)
		}
		if slices.Contains(stewardUnlinkedFormatter, each.ImportPath) {
			test.Errorf("steward's build links %s, so a change to a printer reruns every shard of steward's tests: "+
				"ask formatted_extensions which files cohere formats", each.ImportPath)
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
