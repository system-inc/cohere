//go:build cohere_rules

package driver

// Links every TypeScript rule into this test binary, which the driver's production code does not. The tests built with
// the cohere_rules tag assert findings, fixes and rule settings that only the real rules answer, so a change to a rule
// reruns this binary and only this one.
import _ "github.com/system-inc/cohere/internal/typescript_language/every_rule"

// childCoherePackage is the main package a test builds as the cohere it starts as a child, relative to this one: the
// run lives here, but only a main builds into a program. This binary's is cohere itself, with every rule linked.
const childCoherePackage = "../../command/cohere"
