package changelog

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every entry this module holds can be listed in a release's notes.
func TestEveryEntryOfThisModuleCanBeListed(test *testing.T) {
	test.Parallel()
	if requireError := RequireEntries(filepath.Join("..", "..", "..")); requireError != nil {
		test.Fatal(requireError)
	}
}

func TestAFileThatIsNoEntryIsRefusedSayingWhy(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, contents, says string }{
		{"2026-12/24-9en2kz6.md", "What changed (#9en2kz6).\n", ""},
		{"2026-12/24-9en2kz6.md", "### A part\n\n- One line\n", ""},
		{"2026-12/changelog.md", "What changed.\n", "isn't named for its day and its task"},
		{"24-9en2kz6.md", "What changed.\n", "isn't named for its day and its task"},
		{"2026-12/24-9en2kz6.txt", "What changed.\n", "isn't named for its day and its task"},
		{"2026-02/30-9en2kz6.md", "What changed.\n", "names no day"},
		{"2026-12/24-9en2kz6.md", " \n", "is empty"},
		{"2026-12/24-9en2kz6.md", "What changed.\n\n## 0.2.1\n", "a heading of its own"},
	} {
		requireError := requireEntry(row.name, []byte(row.contents))
		if row.says == "" && requireError != nil {
			test.Errorf("%s holding %q was refused: %v", row.name, row.contents, requireError)
		}
		if row.says != "" && (requireError == nil || !strings.Contains(requireError.Error(), row.says)) {
			test.Errorf("%s holding %q gave %v, want %q", row.name, row.contents, requireError, row.says)
		}
	}
	module := test.TempDir()
	if requireError := RequireEntries(module); requireError == nil {
		test.Error("a folder with no changelog passed as one whose entries are all right")
	}
	if makeError := os.MkdirAll(filepath.Join(module, filepath.FromSlash(EntryDirectory)), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	requireError := RequireEntries(module)
	if requireError == nil || !strings.Contains(requireError.Error(), "holds no entry") {
		test.Errorf("a changelog with no entry gave %v, want a refusal", requireError)
	}
}

// A wrapped line joins the one before it, and nothing else does: a list's items, a heading, a table, a quote and code
// stay as they are written.
func TestOnlyAWrappedLineIsJoined(test *testing.T) {
	test.Parallel()
	const entry = "### `cohere:next`\nOne change that\n*wraps*, for\n#9en2kz6.\n\n" +
		"- An item that\n  wraps too\n- Another\n\n1. First\n2. Second\n\n" +
		"> Said\n\n| a |\n| - |\n\n```sh\ncohere\n  --fix\n```\nAfter\nit."
	const want = "### `cohere:next`\nOne change that *wraps*, for #9en2kz6.\n\n" +
		"- An item that wraps too\n- Another\n\n1. First\n2. Second\n\n" +
		"> Said\n\n| a |\n| - |\n\n```sh\ncohere\n  --fix\n```\nAfter it."
	if got := joinWrapped(entry); got != want {
		test.Errorf("joined as\n%s\nwant\n%s", got, want)
	}
}

func TestAnEntrysPathIsItsDayAndItsFirstTask(test *testing.T) {
	test.Parallel()
	day := time.Date(2026, time.December, 4, 23, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"What changed (#9en2kz6), as #narmj8r asked.": "documentation/changelog/2026-12/04-9en2kz6.md",
		"What changed, with no task.":                 "documentation/changelog/2026-12/04-<task>.md",
	} {
		if got := EntryPath(day, text); got != want {
			test.Errorf("%q goes to %s, want %s", text, got, want)
		}
	}
}

// Two branches that each write down a change on the same day merge with no conflict, and the release cut from the merge
// lists both, in order, and nothing the release before it held, though one of those was reworded since (#narmj8r).
//
// Not parallel: the environment keeps the machine's own git configuration out of EntriesBetween's git as well.
func TestTwoBranchesChangesMergeIntoOneReleasesNotes(test *testing.T) {
	test.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	test.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	module := test.TempDir()
	run := func(arguments ...string) {
		test.Helper()
		identity := []string{"-C", module, "-c", "user.name=fixture", "-c", "user.email=fixture@example.com"}
		command := exec.Command("git", append(identity, arguments...)...)
		if combined, gitError := command.CombinedOutput(); gitError != nil {
			test.Fatalf("git %v: %v: %s", arguments, gitError, combined)
		}
	}
	commit := func(name string, contents string) {
		test.Helper()
		entryPath := filepath.Join(module, filepath.FromSlash(EntryDirectory), filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(entryPath), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(entryPath, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		run("add", ".")
		run("commit", "-q", "-m", name)
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "before entries were files")
	run("tag", "v0.2.1")
	commit("2026-11/30-aaaaaaa.md", "The first change.\n")
	run("tag", "v0.2.2")

	run("switch", "-q", "-c", "one")
	commit("2026-12/24-ccccccc.md", "A change of one branch.\n")
	run("switch", "-q", "-c", "other", "main")
	commit("2026-12/24-bbbbbbb.md", "A change of another,\nover two lines.\n")
	commit("2026-11/30-aaaaaaa.md", "The first change, in better words.\n")
	run("switch", "-q", "main")
	run("merge", "-q", "--no-edit", "one")
	run("merge", "-q", "--no-edit", "other")

	entries, entriesError := EntriesBetween(module, "v0.2.2", "HEAD")
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	want := []string{"A change of another, over two lines.", "A change of one branch."}
	if !slices.Equal(entries, want) {
		test.Errorf("the release lists %q, want %q", entries, want)
	}
	if entries, entriesError = EntriesBetween(module, "v0.2.1", "HEAD"); entriesError != nil || len(entries) != 0 {
		test.Errorf("after a release with no entries the notes list %q, %v, want none", entries, entriesError)
	}
	if _, entriesError = EntriesBetween(module, "v0.2.9", "HEAD"); entriesError == nil {
		test.Error("a release that was never tagged read as one with no entries")
	}
}
