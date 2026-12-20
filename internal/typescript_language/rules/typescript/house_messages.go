package typescript

import (
	// The wording of this package's TypeScript-only rules is in policy/messages/typescript, which registers it in the
	// catalog when it initializes. Go initializes an imported package first, so the messages are held before this
	// package's package-level policy.MessageOf calls take their handles, and a rule without the import would panic
	// when its binary starts.
	_ "github.com/system-inc/cohere/policy/messages/typescript"
)
