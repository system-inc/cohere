// Package link_names reads the local names a package's //go:linkname directives give the linker. The linker matches a
// linkname's local name by its spelling, so a rename breaks the link, and a naming rule leaves that name as it is.
//
// consistency_no_uppercase_initialism and consistency_no_abbreviated_identifier read the directives here, so the two
// cannot drift on where a directive may sit or which field names the declaration. Each looks the name up in its own
// package's scope itself, since a scope question belongs to the rule that asks it, declared on its line of
// rule_inputs.txt (TestEveryScopeQuestionOfARuleIsDeclared).
package link_names

import (
	"strings"

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// LocalNames are the local names of every //go:linkname in any file of the package, in the order the files and their
// comments hold them. A directive may sit anywhere in any file, so one in one file names a declaration in another, and
// it names its local declaration by the first field after the directive.
func LocalNames(context *rule.Context) []string {
	var names []string
	for _, file := range context.Files {
		for _, group := range file.Comments {
			for _, comment := range group.List {
				// A comment's text starts with its `//`, so its first field is `//go:linkname` only when the text
				// starts with it: asked first, the rest are never split (#k8e189q).
				if !strings.HasPrefix(comment.Text, "//go:linkname") {
					continue
				}
				fields := strings.Fields(comment.Text)
				if len(fields) >= 2 && fields[0] == "//go:linkname" {
					names = append(names, fields[1])
				}
			}
		}
	}
	return names
}
