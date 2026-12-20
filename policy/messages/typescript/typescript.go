// Package typescript holds the message files that speak for TypeScript alone, and registers them in the catalog every
// rule renders from (policy.Messages) when it initializes (#m6wfcwn).
//
// They are an embed of their own so that a binary which renders no TypeScript finding does not link them: policy is
// read by the Go rules and the text rules, and every message file it embedded was part of what Go keys their test
// results on, so an edit to a TypeScript rule's wording reran the driver, the dispatcher and the rest. Each TypeScript
// rule package imports this one for its side effect, which runs the registration before the package's own
// package-level policy.MessageOf calls take their handles. A binary that takes a handle without it fails when it
// starts, naming the message, because policy.MessageOf panics on a message the catalog does not hold.
//
// A file belongs here when its `rules` names TypeScript alone, and in policy/messages when it names any other
// language; TestEveryMessageFileIsWhereItsLanguagesPlaceIt holds the split. A file whose rules change language moves in
// the same change.
package typescript

import (
	"embed"
	"io/fs"

	"github.com/system-inc/cohere/policy"
)

//go:embed *.json
var messageFiles embed.FS

// MessageFiles is the files here, at the root, for a test that reads them.
func MessageFiles() fs.FS {
	return messageFiles
}

func init() {
	policy.AddMessageFiles(messageFiles)
}
