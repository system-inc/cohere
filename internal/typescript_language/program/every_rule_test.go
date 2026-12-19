// Links every TypeScript rule into this package's test binary: the package reads the rule catalog, and the catalog
// is filled only by importing the rules (internal/typescript_language/every_rule).
package program_test

import _ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
