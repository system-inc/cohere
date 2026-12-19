// Package every_rule is cohere's TypeScript rules, linked. Importing it is how a binary gets them.
//
// Rules are compiled in rather than loaded, which is what makes them free to run: a rule walks the same AST the
// parser already built, in the same address space, so the five hundredth rule costs what the hundredth does. It also
// means a rule present in the source cannot be silently absent at runtime, which a configuration-driven plugin
// system cannot promise. During the migration this tool replaces, three configurations ran successfully having
// loaded zero plugins.
//
// Each rule package registers its own rules in its own `init` (rule.Register), and this package's only job is to
// import every one of them. A rule package that nothing imports contributes nothing, so dropping one of the blank
// imports below does not fail to compile, it makes those rules quietly stop existing. `TestParityAgainstInventory`
// is what turns that into a visible number.
//
// The catalog's readers (package registry, and internal/driver, which runs it) import no rule, so a change to a
// rule reruns only what links this package. A binary that runs the driver imports this package, and a guard holds
// every one to it (internal/testing/guard).
package every_rule

import (
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/adamic"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/base"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/boundaries"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/core"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/next"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/react"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/structure"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind"
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)
