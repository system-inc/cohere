package policy

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// TestAddedMessageFilesJoinTheCatalogAndNoRuleIsNamedTwice: a file registered after the catalog loaded renders beside
// the first ones, and one naming a rule a loaded file already names is refused, so the two embeds cannot hold the
// same rule twice (#m6wfcwn).
func TestAddedMessageFilesJoinTheCatalogAndNoRuleIsNamedTwice(test *testing.T) {
	test.Parallel()
	catalog, loadMinimalMessagesError := loadMinimalMessages(minimalMessages)
	if loadMinimalMessagesError != nil {
		test.Fatal(loadMinimalMessagesError)
	}
	const added = `{
  "rules": { "TypeScript": "base/consistency-no-other-thing" },
  "messages": { "other": { "text": "This is the other, which names {{count}} things." } }
}`
	if addFilesError := catalog.addFiles(
		fstest.MapFS{"consistency-no-other-thing.json": {Data: []byte(added)}},
	); addFilesError != nil {
		test.Fatalf("a file added after the catalog loaded is refused: %v", addFilesError)
	}
	other := MessageHandle{Rule: "base/consistency-no-other-thing", Id: "other"}
	got := catalog.Render(other, map[string]string{"count": "2"})
	if want := "This is the other, which names 2 things."; got != want {
		test.Errorf("the added message renders %q, want %q", got, want)
	}
	thing := MessageHandle{Rule: "base/consistency-no-thing", Id: "thing"}
	first := catalog.Render(thing, map[string]string{"kind": "class", "count": "3"})
	if !strings.HasPrefix(first, "This is a class") {
		test.Errorf("the first message stopped rendering once a file was added: %q", first)
	}

	const again = `{
  "rules": { "TypeScript": "base/consistency-no-thing" },
  "messages": { "thing": { "text": "A second file for the same rule." } }
}`
	addFilesError := catalog.addFiles(fstest.MapFS{"consistency-no-thing.json": {Data: []byte(again)}})
	if addFilesError == nil || !strings.Contains(addFilesError.Error(), "base/consistency-no-thing") {
		test.Errorf("a rule named by two files, one added after the other, loaded (%v)", addFilesError)
	}
	if emptyError := catalog.addFiles(fstest.MapFS{}); emptyError == nil {
		test.Error("an empty set of files was added")
	}
}

// TestTheEmbedHoldsOnlyTheFilesAtItsRoot: the pattern `messages/*.json` never reaches policy/messages/typescript, whose
// files the package of that name embeds and registers. A file in both would be a rule named twice, which the catalog
// refuses when it registers them, and this names the cause.
func TestTheEmbedHoldsOnlyTheFilesAtItsRoot(test *testing.T) {
	test.Parallel()
	files := 0
	walkError := fs.WalkDir(messageFiles, ".", func(name string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			if name != "." && name != "messages" {
				test.Errorf("the embed holds the directory %s, so its files read as policy's own", name)
			}
			return nil
		}
		if strings.Count(name, "/") != 1 || !strings.HasSuffix(name, ".json") {
			test.Errorf("the embed holds %s, which is not a file at the root of messages", name)
		}
		files++
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if files == 0 {
		test.Fatal("the embed holds no file, so this test compared nothing")
	}
}

const missingMessageChildVariable = "COHERE_POLICY_MESSAGE_CHILD"

// handleTakenAtStart is a package-level handle, as a TypeScript rule package takes its handles: in the copy of this
// test binary that TestABinaryWithoutTheTypeScriptMessagesFailsAtStartNamingTheMessage starts, it names a
// TypeScript-only message, so taking it runs while the package initializes, before main and before any test.
var handleTakenAtStart = takeHandleNamedByTheParent()

// takeHandleNamedByTheParent takes the handle the parent names in missingMessageChildVariable, as "rule id", and
// none when the variable is unset, so every other run of this binary initializes as it would without it.
func takeHandleNamedByTheParent() MessageHandle {
	named := os.Getenv(missingMessageChildVariable)
	if named == "" {
		return MessageHandle{}
	}
	rule, id, _ := strings.Cut(named, " ")
	return MessageOf(rule, id)
}

// TestABinaryWithoutTheTypeScriptMessagesFailsAtStartNamingTheMessage: this test binary links policy and not
// policy/messages/typescript, as a program would that took a TypeScript rule's handle and left out the import. It
// starts a copy of itself whose package-level handleTakenAtStart names the first message of a TypeScript-only file,
// and the copy must stop while it initializes, with a panic naming the rule and the message, rather than start and
// carry on with an empty text or the id (#m6wfcwn). The copy runs verbose, so a test it reached would print its
// run line, and the panic's stack names the package's initialization.
func TestABinaryWithoutTheTypeScriptMessagesFailsAtStartNamingTheMessage(test *testing.T) {
	test.Parallel()
	if handleTakenAtStart != (MessageHandle{}) {
		test.Fatalf("this binary took a handle on %+v at start and reached its tests", handleTakenAtStart)
	}
	rule, id := firstTypeScriptOnlyMessage(test)
	child := exec.Command(
		os.Args[0],
		"-test.v",
		"-test.run=^TestABinaryWithoutTheTypeScriptMessagesFailsAtStartNamingTheMessage$",
	)
	child.Env = append(os.Environ(), missingMessageChildVariable+"="+rule+" "+id)
	output, childError := child.CombinedOutput()
	if childError == nil {
		test.Fatalf("a binary without policy/messages/typescript took a handle on %s %q and started:\n%s", rule, id,
			output)
	}
	if want := `policy/messages: ` + rule + ` has no message "` + id + `"`; !strings.Contains(string(output), want) {
		test.Errorf("the binary stopped without naming the missing message, want %q in:\n%s", want, output)
	}
	if strings.Contains(string(output), "=== RUN") {
		test.Errorf("the binary reached a test before it stopped, so the handle was taken after start:\n%s", output)
	}
	if !strings.Contains(string(output), "cohere/policy.init") {
		test.Errorf("the binary's panic is not in the package's initialization, so it did not stop at start:\n%s",
			output)
	}
}

// firstTypeScriptOnlyMessage is a TypeScript rule and message id read from the first file of messages/typescript.
func firstTypeScriptOnlyMessage(test *testing.T) (string, string) {
	test.Helper()
	paths, globError := filepath.Glob(filepath.Join("messages", "typescript", "*.json"))
	if globError != nil || len(paths) == 0 {
		test.Fatalf("no TypeScript-only message file under messages/typescript (%v)", globError)
	}
	data, readFileError := os.ReadFile(paths[0])
	if readFileError != nil {
		test.Fatal(readFileError)
	}
	var file struct {
		Rules    map[string]string          `json:"rules"`
		Messages map[string]json.RawMessage `json:"messages"`
	}
	if unmarshalError := json.Unmarshal(data, &file); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	for id := range file.Messages {
		return file.Rules[MessageLanguageTypeScript], id
	}
	test.Fatalf("%s holds no message", paths[0])
	return "", ""
}
