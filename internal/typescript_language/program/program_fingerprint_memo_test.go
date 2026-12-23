package program

import (
	"crypto/sha256"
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
