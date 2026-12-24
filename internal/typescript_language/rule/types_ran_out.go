package rule

import "errors"

// ErrorTypesRanOut is why the walk stopped a rule on a file: one of its questions asked for more types, a deeper or
// larger one, a costlier comparison or a longer body than TypeScript's checker works out. It answers all the same,
// `any` for a type that is not `any` or "no" for two types it didn't finish comparing, so nothing the rule says of the
// file could be trusted (#yt7tswg).
var ErrorTypesRanOut = errors.New("a question of the rule's asked more of TypeScript's checker than it works out")
