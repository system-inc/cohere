package program

import (
	"crypto/sha256"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// memoOptions are options a memo test's rule is bound to: a folder, and in the rows that ask for it a function, which
// no two values can be told equal by.
type memoOptions struct {
	folder string
	accept func(name string) bool
}

// A fingerprint that panics answers no asker, and the walk names the rule with its panic once, whether it was asked for
// or only begun (#hx41vaa). A rule whose fingerprint was computed is not named.
func TestTheMemoNamesEachFingerprintThatPanicked(test *testing.T) {
	test.Parallel()
	bound := func(name string, fingerprint func() [sha256.Size]byte) rule.Bound {
		return rule.Bind(rule.Rule[rule.NoOptions]{
			Name:         name,
			ProgramReads: rule.ReadsOtherFiles,
			ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
				return fingerprint()
			},
		}, rule.Configured(rule.NoOptions{}))
	}
	memo := newProgramFingerprintMemo(true)
	asked := bound("test-asked", func() [sha256.Size]byte { panic("asked") })
	var wait sync.WaitGroup
	for range 16 {
		wait.Go(func() {
			if _, usable := memo.fingerprint(&Graph{}, asked, "", ""); usable {
				test.Error("a fingerprint that panicked was answered as one to key by")
			}
		})
	}
	wait.Wait()
	memo.begin(&Graph{}, bound("test-begun", func() [sha256.Size]byte { panic("begun") }), "", "")
	memo.begin(&Graph{}, bound("test-computed", func() [sha256.Size]byte { return [sha256.Size]byte{1} }), "", "")

	named := []string{}
	for _, crash := range memo.crashes(&Graph{}) {
		named = append(named, crash.RuleName+": "+crash.Cause.Error())
	}
	slices.Sort(named)
	if want := []string{"test-asked: asked", "test-begun: begun"}; !slices.Equal(named, want) {
		test.Errorf("the memo names %v, want %v", named, want)
	}
}

// Repositories whose options decode to equal values share one fingerprint, and one whose options decode to another
// value has its own, whatever the bytes and the settings file they came from (#6ytze9x, #54xcjd8). Sixteen askers at
// once ask under each key, as a walk's workers do. Options holding a function are never told equal, so they are
// computed once for each key and no more.
func TestTheMemoComputesOneFingerprintForEachValueOptionsDecodeTo(test *testing.T) {
	test.Parallel()
	accept := func(string) bool { return true }
	for name, row := range map[string]struct {
		// folders is what each settings file's registry decodes the one spelling to.
		folders      map[string]memoOptions
		computations int32
	}{
		"equal in every repository": {
			folders: map[string]memoOptions{
				"":    {folder: "/p"},
				"one": {folder: "/p"},
				"two": {folder: "/p"},
			},
			computations: 1,
		},
		"a relative folder in each repository": {
			folders: map[string]memoOptions{
				"":    {folder: "/p"},
				"one": {folder: "/p/one"},
				"two": {folder: "/p/two"},
			},
			computations: 3,
		},
		"two of three equal": {
			folders: map[string]memoOptions{
				"":    {folder: "/p"},
				"one": {folder: "/p/one"},
				"two": {folder: "/p"},
			},
			computations: 2,
		},
		"options holding a function": {
			folders: map[string]memoOptions{
				"":    {folder: "/p", accept: accept},
				"one": {folder: "/p", accept: accept},
			},
			computations: 2,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			var computations atomic.Int32
			subject := rule.Rule[memoOptions]{
				Name:         "test-memo",
				ProgramReads: rule.ReadsOtherFiles,
				ProgramFingerprint: func(_ rule.Program, options rule.Given[memoOptions]) [sha256.Size]byte {
					computations.Add(1)
					decoded, _ := options.Read()
					return sha256.Sum256([]byte(decoded.folder))
				},
			}
			memo := newProgramFingerprintMemo(true)
			var wait sync.WaitGroup
			for range 16 {
				for registry, options := range row.folders {
					wait.Go(func() {
						bound := rule.Bind(subject, rule.Configured(options))
						memo.begin(&Graph{}, bound, "same bytes", registry)
						fingerprint, usable := memo.fingerprint(&Graph{}, bound, "same bytes", registry)
						if !usable || fingerprint != sha256.Sum256([]byte(options.folder)) {
							test.Errorf("the options of settings file %q took another folder's fingerprint", registry)
						}
					})
				}
			}
			wait.Wait()
			if computations.Load() != row.computations {
				test.Errorf("computed %d fingerprints, want %d", computations.Load(), row.computations)
			}
		})
	}
}
