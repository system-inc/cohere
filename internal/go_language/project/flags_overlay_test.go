package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// overlayTree writes a module at root, holding greeting/greeting.go, and replacements in outside, a directory beside
// it, and returns root and outside.
func overlayTree(test *testing.T) (string, string) {
	test.Helper()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	root, outside := filepath.Join(base, "module"), filepath.Join(base, "outside")
	for path, contents := range map[string]string{
		filepath.Join(root, "go.mod"):                  "module example.com/flags\n\ngo 1.24\n",
		filepath.Join(root, "greeting", "greeting.go"): "package greeting\n",
		filepath.Join(outside, "one.go"):               "package greeting\n",
	} {
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root, outside
}

// readOverlay writes replace as an overlay file beside root and reads it into root's census.
func readOverlay(test *testing.T, root string, replace map[string]string) (Census, Census, FlagsOverlay, error) {
	test.Helper()
	workspace, workspaceError := ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := TakeCensus(workspace, settings_file.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": replace})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlayFile := filepath.Join(filepath.Dir(root), "overlay.json")
	if writeError := os.WriteFile(overlayFile, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	read, overlay, readError := ReadFlagsOverlay(root, []string{"-mod=mod", "-overlay=" + overlayFile}, census,
		settings_file.IgnoreScope{})
	return census, read, overlay, readError
}

// A virtual file a module holds where go's walk reads source is a member at its replacement's path, ours and counted,
// with the census handed in untouched; one go never reads, below testdata, outside every module, named as no source
// is, or deleted with no replacement, is no member (#b5shc3f).
func TestAFlagsOverlaysMembersAreTheVirtualFilesGoReads(test *testing.T) {
	test.Parallel()
	root, outside := overlayTree(test)
	one := filepath.Join(outside, "one.go")
	before, census, overlay, readError := readOverlay(test, root, map[string]string{
		filepath.Join(root, "greeting", "one_adapter.go"):        one,
		filepath.Join(root, "greeting", "testdata", "never.go"):  one,
		filepath.Join(filepath.Dir(root), "elsewhere", "far.go"): one,
		filepath.Join(root, "greeting", "_skipped.go"):           one,
		filepath.Join(root, "greeting", "notes.txt"):             one,
		filepath.Join(root, "greeting", "deleted.go"):            "",
	})
	if readError != nil {
		test.Fatal(readError)
	}
	want := []PlacedFile{{Real: one, Virtual: filepath.Join(root, "greeting", "one_adapter.go")}}
	if !slices.Equal(overlay.Files, want) {
		test.Errorf("the members are %+v, want %+v", overlay.Files, want)
	}
	if !slices.Contains(census.Files, one) || !slices.Contains(census.Ours, one) || len(census.Files) != 2 {
		test.Errorf("the census holds %v, ours %v, want greeting.go and %s", census.Files, census.Ours, one)
	}
	if slices.Contains(before.Files, one) || len(before.Files) != 1 {
		test.Errorf("the census handed in moved: %v", before.Files)
	}
}

// Each overlay the census can't take whole is refused in words, never read in part (#b5shc3f): an overlay that can't
// be read or decoded, a virtual name on the disk, a replacement the census already counts, one replacement at two
// virtual names, a cgo replacement, and every replacement whose name go/build reads otherwise than its virtual name.
func TestAFlagsOverlayTheCensusCannotTakeIsRefusedInWords(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name string
		// replace is the overlay's Replace, each path from the tree's root; a replacement named outside/ is written
		// there first, holding contents.
		replace  map[string]string
		contents string
		want     string
	}{
		{"a virtual name on the disk", map[string]string{"greeting/greeting.go": "outside/one.go"}, "",
			"a file on the disk"},
		{"a replacement the census counts", map[string]string{"greeting/copy.go": "greeting/greeting.go"}, "",
			"judged twice"},
		{"one replacement at two names", map[string]string{"greeting/a.go": "outside/one.go",
			"greeting/b.go": "outside/one.go"}, "", "judged twice"},
		{"a cgo replacement", map[string]string{"greeting/a.go": "outside/one.go"},
			"package greeting\n\nimport \"C\"\n", `imports "C"`},
		{"an underscore", map[string]string{"greeting/a.go": "outside/_one.go"}, "", "to go/build"},
		{"a dot", map[string]string{"greeting/a.go": "outside/.one.go"}, "", "to go/build"},
		{"an assembly file", map[string]string{"greeting/a.go": "outside/one.s"}, "", "to go/build"},
		{"a test file", map[string]string{"greeting/a.go": "outside/one_test.go"}, "", "to go/build"},
		{"a virtual test file", map[string]string{"greeting/a_test.go": "outside/one.go"}, "", "to go/build"},
		{"an operating system", map[string]string{"greeting/a.go": "outside/one_linux.go"}, "", "to go/build"},
		{"another architecture", map[string]string{"greeting/a_amd64.go": "outside/one_arm64.go"}, "",
			"to go/build"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root, outside := overlayTree(test)
			base := filepath.Dir(root)
			replace := map[string]string{}
			for virtual, real := range testCase.replace {
				replace[filepath.Join(root, virtual)] = filepath.Join(root, real)
				if strings.HasPrefix(real, "outside/") {
					replace[filepath.Join(root, virtual)] = filepath.Join(base, real)
					contents := testCase.contents
					if contents == "" {
						contents = "package greeting\n"
					}
					written := filepath.Join(outside, strings.TrimPrefix(real, "outside/"))
					if writeError := os.WriteFile(written, []byte(contents), 0o644); writeError != nil {
						test.Fatal(writeError)
					}
				}
			}
			_, _, _, readError := readOverlay(test, root, replace)
			if readError == nil || !strings.Contains(readError.Error(), testCase.want) {
				test.Errorf("want a refusal saying %q, got %v", testCase.want, readError)
			}
		})
	}
	root, _ := overlayTree(test)
	workspace, workspaceError := ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := TakeCensus(workspace, settings_file.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	undecoded := filepath.Join(filepath.Dir(root), "undecoded.json")
	if writeError := os.WriteFile(undecoded, []byte("{"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, overlayFile := range []string{filepath.Join(filepath.Dir(root), "missing.json"), undecoded} {
		if _, _, readError := ReadFlagsOverlay(root, []string{"-overlay=" + overlayFile}, census,
			settings_file.IgnoreScope{}); readError == nil || !strings.Contains(readError.Error(), "overlay") {
			test.Errorf("the overlay %s was not refused in words: %v", overlayFile, readError)
		}
	}
}

// An entry outside the workspace's modules for a file on the disk, replaced or deleted, is no member and no refusal:
// it is kept in Outside, with its replacement or none, for the run to name, since go compiles other bytes there than
// the load parses (#81c012z). One outside them for a name no disk holds stays go's alone, in neither.
func TestAFlagsOverlayOverAFileOutsideTheWorkspaceIsKeptToBeNamed(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name     string
		replaced bool
	}{{"replaced", true}, {"deleted", false}} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root, outside := overlayTree(test)
			onDisk := filepath.Join(outside, "one.go")
			replacement := ""
			if testCase.replaced {
				replacement = filepath.Join(outside, "two.go")
				if writeError := os.WriteFile(replacement, []byte("package greeting\n"), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			_, _, overlay, readError := readOverlay(test, root, map[string]string{
				onDisk:                              replacement,
				filepath.Join(outside, "absent.go"): filepath.Join(outside, "one.go"),
			})
			if readError != nil {
				test.Fatal(readError)
			}
			want := []PlacedFile{{Real: replacement, Virtual: onDisk}}
			if !slices.Equal(overlay.Outside, want) || len(overlay.Files) != 0 {
				test.Errorf("outside %+v and members %+v, want outside %+v and no member", overlay.Outside,
					overlay.Files, want)
			}
		})
	}
}
