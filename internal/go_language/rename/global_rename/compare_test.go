package global_rename

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// Compare reads a load of the rewrite against the expectation and returns what differs as data: nothing for the
// plan's own rewrite, and for a rewrite that also renames a local the plan never touched, each of its identifiers,
// in its file, at the offset an edit there would have, under the name it was expected to keep.
func TestCompareReportsAPlantedMismatchAsData(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": `package a

type Record struct{ GroupID string }
`,
		"internal/b/b.go": `package b

import "fixture/internal/a"

func Build() string {
	record := a.Record{GroupID: "x"}
	pointer := &record
	return pointer.GroupID
}
`,
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(
		test,
		loaded,
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{RenameUnproven: true})
	requireAccepted(test, result, 1)
	expectation := Expect(loaded, result)
	files, rewriteError := RewrittenFiles(result)
	if rewriteError != nil {
		test.Fatal(rewriteError)
	}
	if len(files) != 2 {
		test.Fatalf("want a.go and b.go rewritten, got %d files", len(files))
	}

	clean, cleanError := workspace.LoadWithOverlay(fixture.root, nil, files)
	if cleanError != nil {
		test.Fatal(cleanError)
	}
	if verification := Compare(expectation, clean); verification.Compared == 0 ||
		len(verification.Mismatches) != 0 {
		test.Fatalf(
			"the plan's own rewrite: %d compared, mismatches %v",
			verification.Compared,
			verification.Mismatches,
		)
	}

	importerFilename := filepath.Join(loaded.Root, "internal/b/b.go")
	original := fixture.read(test, "internal/b/b.go")
	planted := maps.Clone(files)
	planted[importerFilename] = []byte(strings.ReplaceAll(string(files[importerFilename]), "pointer", "pointed"))
	reloaded, reloadError := workspace.LoadWithOverlay(fixture.root, nil, planted)
	if reloadError != nil {
		test.Fatal(reloadError)
	}
	verification := Compare(expectation, reloaded)
	if len(verification.Mismatches) != 2 {
		test.Fatalf("want the local's declaration and its use, got %v", verification.Mismatches)
	}
	wantOffsets := []int{strings.Index(original, "pointer"), strings.LastIndex(original, "pointer")}
	for index, mismatch := range verification.Mismatches {
		if mismatch.Kind != MismatchKindIdentifier ||
			mismatch.Package != "fixture/internal/b" ||
			mismatch.Filename != importerFilename ||
			mismatch.Offset != wantOffsets[index] ||
			mismatch.Expected.Name != "pointer" ||
			mismatch.Actual.Name != "pointed" ||
			mismatch.Expected.Key != mismatch.Actual.Key ||
			!strings.Contains(mismatch.Expected.Key, "declared:"+importerFilename) {
			test.Fatalf("mismatch %d, want it at offset %d: %+v", index, wantOffsets[index], mismatch)
		}
	}
	if fixture.read(test, "internal/b/b.go") != original {
		test.Fatal("comparing wrote b.go")
	}
}

// A selection's key holds the path go/types took to the member, so a rename that moves a selector from an outer
// struct's field to an embedded one's, or back, reads back otherwise even where both declare the name alike.
func TestAFingerprintHoldsThePathToAPromotedField(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype inner struct{ count int }\n\n" +
			"type outer struct {\n\tname string\n\tinner\n}\n\n" +
			"func Read() int { return outer{}.count + inner{}.count }\n",
	})
	fingerprints, _ := Fingerprint(fixture.load(test))
	var paths []string
	for _, records := range fingerprints["fixture/internal/a"] {
		for _, record := range records {
			if _, selection, selected := strings.Cut(record.Key, "|selection "); selected && record.Name == "count" {
				paths = append(paths, selection)
			}
		}
	}
	if want := []string{"0 [1 0] false", "0 [0] false"}; !slices.Equal(paths, want) {
		test.Errorf("the selectors of count hold the paths %q, want %q", paths, want)
	}
}
