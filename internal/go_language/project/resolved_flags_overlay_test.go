package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linkedOverlay writes overlayTree's module, a link to the directory holding it, and an overlay naming one virtual file
// of the module through the link, and returns the resolved root, the overlay's path, the flags naming it, and the
// virtual and replacement paths in resolved form.
func linkedOverlay(test *testing.T) (string, string, string, string, string) {
	test.Helper()
	root, outside := overlayTree(test)
	link := filepath.Join(resolvedTemporary(test), "linked")
	if linkError := os.Symlink(filepath.Dir(root), link); linkError != nil {
		test.Fatal(linkError)
	}
	virtual := filepath.Join(root, "greeting", "one_adapter.go")
	linkedVirtual := filepath.Join(link, filepath.Base(root), "greeting", "one_adapter.go")
	replacement := filepath.Join(outside, "one.go")
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": {linkedVirtual: replacement}})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlay := filepath.Join(resolvedTemporary(test), "overlay.json")
	if writeError := os.WriteFile(overlay, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return root, overlay, "-mod=mod -overlay=" + overlay + " -tags=one", virtual, replacement
}

// resolvedTemporary is a directory of test's own with its links resolved.
func resolvedTemporary(test *testing.T) string {
	test.Helper()
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return directory
}

// handedCopy is the overlay file the flags name, and its Replace.
func handedCopy(test *testing.T, flags string) (string, map[string]string) {
	test.Helper()
	for _, flag := range strings.Fields(flags) {
		if name, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "="); name == "overlay" {
			contents, readError := os.ReadFile(value)
			if readError != nil {
				test.Fatal(readError)
			}
			var decoded struct {
				Replace map[string]string
			}
			if decodeError := json.Unmarshal(contents, &decoded); decodeError != nil {
				test.Fatal(decodeError)
			}
			return value, decoded.Replace
		}
	}
	test.Fatalf("the flags %q name no overlay", flags)
	return "", nil
}

// An overlay spelled through a link is handed to go as a copy in temporary, every path in its resolved form, named by
// its contents and readable by this account alone, the other flags kept in their places (#rtdekb1). An overlay already
// in resolved form, and flags with none, come back as given, with nothing written.
func TestAnOverlaySpelledThroughALinkIsHandedToGoResolved(test *testing.T) {
	test.Parallel()
	root, overlay, flags, virtual, replacement := linkedOverlay(test)
	temporary := resolvedTemporary(test)
	handed, handedError := ResolvedFlagsOverlay(root, flags, temporary)
	if handedError != nil {
		test.Fatal(handedError)
	}
	copyPath, replace := handedCopy(test, handed)
	if filepath.Dir(copyPath) != temporary || copyPath == overlay {
		test.Errorf("the copy is at %s, want a file in %s", copyPath, temporary)
	}
	if len(replace) != 1 || replace[virtual] != replacement {
		test.Errorf("the copy replaces %v, want %s with %s", replace, virtual, replacement)
	}
	if !strings.HasPrefix(handed, "-mod=mod -overlay=") || !strings.HasSuffix(handed, " -tags=one") {
		test.Errorf("the flags are %q, want -mod=mod and -tags=one kept in their places", handed)
	}
	if information, statError := os.Lstat(copyPath); statError != nil || information.Mode().Perm() != 0o600 {
		test.Errorf("the copy's mode is %v (%v), want 0600", information.Mode(), statError)
	}
	again, againError := ResolvedFlagsOverlay(root, flags, temporary)
	if againError != nil || again != handed {
		test.Errorf("a second reading handed %q (%v), want the same copy, %q", again, againError, handed)
	}

	// The same overlay written in resolved form, and flags with no overlay, are left as they are.
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": {virtual: replacement}})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	if writeError := os.WriteFile(overlay, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	untouched := resolvedTemporary(test)
	for _, given := range []string{flags, "-mod=mod -tags=one"} {
		handed, handedError := ResolvedFlagsOverlay(root, given, untouched)
		if handedError != nil || handed != given {
			test.Errorf("the flags %q came back as %q (%v), want them as given", given, handed, handedError)
		}
	}
	if entries, readError := os.ReadDir(untouched); readError != nil || len(entries) != 0 {
		test.Errorf("an overlay already resolved wrote %d files (%v), want none", len(entries), readError)
	}
}

// A file already at the copy's name is used only when it is a regular file this user owns and no other can write,
// holding exactly the copy's bytes: a link planted there, a file with other bytes, and one with the right bytes that
// the group alone or others alone can write are each replaced by a copy of this process's own, 0600, and the link's
// target is never written (#rtdekb1). A file another account owns can't be planted by a test running as one user
// (ownedHere).
func TestAnOverlayCopysNameIsNeverTrusted(test *testing.T) {
	test.Parallel()
	root, _, flags, virtual, replacement := linkedOverlay(test)
	learned, learnError := ResolvedFlagsOverlay(root, flags, resolvedTemporary(test))
	if learnError != nil {
		test.Fatal(learnError)
	}
	learnedPath, _ := handedCopy(test, learned)
	name := filepath.Base(learnedPath)
	copied, copiedError := os.ReadFile(learnedPath)
	if copiedError != nil {
		test.Fatal(copiedError)
	}
	writable := map[string]os.FileMode{
		"the right bytes writable by the group": 0o664,
		"the right bytes writable by others":    0o646,
	}
	for _, plant := range []string{"a link", "other bytes", "the right bytes writable by the group",
		"the right bytes writable by others"} {
		test.Run(plant, func(test *testing.T) {
			test.Parallel()
			temporary := resolvedTemporary(test)
			target := filepath.Join(resolvedTemporary(test), "target.json")
			if writeError := os.WriteFile(target, []byte(`{"Replace":{}}`), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			planted := filepath.Join(temporary, name)
			switch plant {
			case "a link":
				if linkError := os.Symlink(target, planted); linkError != nil {
					test.Fatal(linkError)
				}
			case "other bytes":
				if writeError := os.WriteFile(planted, []byte(`{"Replace":{}}`), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			default:
				if writeError := os.WriteFile(planted, copied, 0o644); writeError != nil {
					test.Fatal(writeError)
				}
				// Set after the write, which the process's umask narrows, one write bit apart from the owner's each, so
				// each half of ownedHere's mask is pinned alone.
				if modeError := os.Chmod(planted, writable[plant]); modeError != nil {
					test.Fatal(modeError)
				}
			}
			handed, handedError := ResolvedFlagsOverlay(root, flags, temporary)
			if handedError != nil {
				test.Fatal(handedError)
			}
			copyPath, replace := handedCopy(test, handed)
			if copyPath != planted || replace[virtual] != replacement {
				test.Errorf("go is handed %s replacing %v, want %s replacing %s", copyPath, replace, planted, virtual)
			}
			information, statError := os.Lstat(planted)
			if statError != nil || !information.Mode().IsRegular() || information.Mode().Perm() != 0o600 {
				test.Errorf("the copy's name holds %v (%v), want a regular file of mode 0600", information.Mode(),
					statError)
			}
			if contents, readError := os.ReadFile(target); readError != nil || string(contents) != `{"Replace":{}}` {
				test.Errorf("the planted link's target was written: %q (%v)", contents, readError)
			}
		})
	}
}
