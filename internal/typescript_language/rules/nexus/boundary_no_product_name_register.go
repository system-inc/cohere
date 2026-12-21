package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/boundary-no-product-name.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// Its decoder is the file-name rules' one: no option is read, and the run's project root is taken, so only the files
// inside the project have their names judged. Without a root the rule still judges the names, comments and strings a
// file holds.
func init() {
	rule.Register(rule.Registration[ProjectRootOptions]{
		Rule:     BoundaryNoProductName,
		DecodeAt: decodeProjectRootOptions,
	})
}
