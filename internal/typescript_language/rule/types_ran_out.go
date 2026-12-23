package rule

import "errors"

// ErrorTypesRanOut is why the walk stopped a rule on a file: one of its questions cost more types than TypeScript's
// checker works out for one statement, or a type nested deeper, or a union held more members, than it goes. It answers
// `any` there, for a type that is not `any`, so nothing the rule says of the file could be trusted (#yt7tswg).
var ErrorTypesRanOut = errors.New("one question cost more types than TypeScript's checker works out for one statement")
