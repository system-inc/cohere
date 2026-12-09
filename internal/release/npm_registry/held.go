package npm_registry

import "fmt"

// Held reports whether npm already holds packageName at version, read once from its full document and never waited
// for. A release's publish asks it before each `npm publish`, so a publish run again after an attempt that published
// some packages and then stopped, a wait that reached its bound among them, skips what npm already has rather than
// failing on npm's refusal to publish a version twice.
//
// A 404, or a document holding other versions, is not held. A version npm holds and does not serve yet reads as not
// held too, so its publish is refused as a second one; that is a failure the next run clears, once npm serves it. An
// answer that says nothing about the version, a 5xx, a body that is not JSON, or no answer at all, is an error rather
// than a guess either way.
func Held(version string, packageName string, fetch Fetch) (bool, error) {
	holds, _, readError := documentHolds(fetch, packageName, FullDocumentAccept, version)
	if readError != nil {
		return false, fmt.Errorf("the full document of %s %w", packageName, readError)
	}
	return holds, nil
}
