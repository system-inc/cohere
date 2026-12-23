package program

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule that arrives under a second value of its options, as in a folder with settings of its own, has parts of its
// own there, since one read under the other value would be another rule's. Under equal options it has the same.
func TestARuleKeepsPartsForEachValueOfItsOptions(test *testing.T) {
	test.Parallel()
	type options struct{ Depth int }
	subject := rule.Rule[options]{
		Name: "test/kept",
		AnswerKept: func(rule.Context, rule.Given[options], []byte) ([sha256.Size]byte, bool) {
			return [sha256.Size]byte{}, false
		},
	}
	parts := &walkKeptParts{
		reuse: &FindingsReuse{loadParts: func() *KeptPartsSection { return nil }},
		rules: map[string][]*keptRuleParts{},
	}
	programFingerprint := [sha256.Size]byte{1}
	first := parts.of(rule.Bind(subject, rule.Configured(options{Depth: 1})), programFingerprint)
	second := parts.of(rule.Bind(subject, rule.Configured(options{Depth: 2})), programFingerprint)
	again := rule.Bind(subject, rule.Configured(options{Depth: 1}))
	switch {
	case first == nil || second == nil:
		test.Fatal("the rule has no parts under one of its two options")
	case first == second || first.key == second.key:
		test.Error("the rule's two options share parts, or a key the next run would find them by")
	case parts.of(again, programFingerprint) != first || parts.handed(again) != rule.KeptParts(first):
		test.Error("the rule bound again under its first options has other parts")
	case parts.of(again, [sha256.Size]byte{}) != nil:
		test.Error("a rule with no fingerprint this run, whose findings never replay, keeps parts")
	}
}

// Options are spelled the same wherever the tree sits, so a copy finds the parts it came with, and a path outside the
// tree stays as it is.
func TestOptionsAreSpelledWithoutTheRoot(test *testing.T) {
	test.Parallel()
	type options struct{ Root, File, Outside string }
	spelled := func(root string) string {
		return NewPathAnchor(root).withoutRoot(rule.Bind(rule.Rule[options]{Name: "test/kept"}, rule.Configured(options{
			Root:    root,
			File:    root + "/source/Color.ts",
			Outside: "/elsewhere/Color.ts",
		})).OptionsText())
	}
	if here, there := spelled("/one/Tree"), spelled("/two/deeper/Copy"); here != there {
		test.Errorf("a tree's options are spelled\n%s\nand its copy's\n%s", here, there)
	}
	anchor := PathAnchor{spelled: "/tmp/Link", resolved: "/private/tmp/Tree"}
	linked, target := anchor.withoutRoot(`"/tmp/Link/source"`), anchor.withoutRoot(`"/private/tmp/Tree/source"`)
	if linked == target || linked != `"root:source"` {
		test.Errorf("a folder by its link is spelled %s and by its target %s, want two", linked, target)
	}
	if one, other := spelled("/one/Tree"), NewPathAnchor("/other").withoutRoot("\"/one/Tree/source\""); one == "" ||
		other != "\"/one/Tree/source\"" {
		test.Errorf("a path of another tree is spelled %s", other)
	}
}

// A part is found again only under the findings key, the settings and the program fingerprint it was read under.
func TestPartsRestOnWhatFindingsDo(test *testing.T) {
	test.Parallel()
	keep := rule.Bind(rule.Rule[rule.NoOptions]{
		Name: "test/kept",
		AnswerKept: func(rule.Context, rule.Given[rule.NoOptions], []byte) ([sha256.Size]byte, bool) {
			return [sha256.Size]byte{}, false
		},
	}, rule.Given[rule.NoOptions]{})
	keyUnder := func(findingsKey byte, settings byte, programFingerprint byte) [sha256.Size]byte {
		parts := &walkKeptParts{
			reuse: &FindingsReuse{
				key:       [sha256.Size]byte{findingsKey},
				loadParts: func() *KeptPartsSection { return nil },
			},
			settings: [sha256.Size]byte{settings},
			rules:    map[string][]*keptRuleParts{},
		}
		return parts.of(keep, [sha256.Size]byte{programFingerprint}).key
	}
	first, again := keyUnder(1, 1, 1), keyUnder(1, 1, 1)
	if first != again {
		test.Error("a rule's key differs between two runs alike")
	}
	if first == keyUnder(2, 1, 1) || first == keyUnder(1, 2, 1) || first == keyUnder(1, 1, 2) {
		test.Error("a rule's key holds under another findings key, other settings or another program fingerprint")
	}
}

// An index that couldn't be joined panics for every file that asks for it, and is never handed out as nothing.
func TestAnIndexThatPanicsPanicsForEveryFile(test *testing.T) {
	test.Parallel()
	parts := &keptRuleParts{}
	joins := 0
	for range 2 {
		func() {
			defer func() {
				if recovered := recover(); recovered != "no index" {
					test.Errorf("asked for an index that couldn't be joined, and it panicked with %v", recovered)
				}
			}()
			parts.Index(func() rule.KeptIndex {
				joins++
				panic("no index")
			})
		}()
	}
	if joins != 1 {
		test.Errorf("joined %d times, want once", joins)
	}
}

// A rule that keeps parts and has none this walk, as on a runtime's program, has nobody to ask, so nothing it was
// answered holds.
func TestAnswersHoldOnlyWhereThePartsAre(test *testing.T) {
	test.Parallel()
	entry := LintCacheEntry{Answers: []LintCacheAnswer{{Rule: "test/kept", Digest: askedNothing}}}
	keys := cacheKeys{keepsParts: map[string]bool{"test/kept": true}}
	if keys.answersHold("test/kept", entry) {
		test.Error("answers hold for a rule with no parts this walk")
	}
	if !keys.answersHold("test/other", entry) {
		test.Error("a rule that keeps no parts is held to answers")
	}
}

// The settings a part rests on are the run's and every nested repository's.
func TestEverySettingsHoldsANestedRepositorys(test *testing.T) {
	test.Parallel()
	settingsOf := func(own byte, nested byte) [sha256.Size]byte {
		inner := &settings.Configuration{Root: "/project/libraries/inner"}
		inner.KeepSettingsFingerprint([sha256.Size]byte{nested})
		configuration := &settings.Configuration{Root: "/project"}
		configuration.KeepSettingsFingerprint([sha256.Size]byte{own})
		configuration.AttachNested([]settings.NestedRepository{{Directory: inner.Root, Configuration: inner}})
		return everySettings(&Graph{LintConfiguration: configuration})
	}
	if settingsOf(1, 1) == settingsOf(2, 1) || settingsOf(1, 1) == settingsOf(1, 2) {
		test.Error("a part holds under other settings than it was read under")
	}
}
