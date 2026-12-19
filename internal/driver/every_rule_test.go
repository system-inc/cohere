// Links every TypeScript rule into the driver's test binary, which the driver's production code no longer does. The
// tests assert findings, fixes and set names that only the real rules answer, so every one of them links the rules,
// and a change to a rule reruns them all.
package driver

import _ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
