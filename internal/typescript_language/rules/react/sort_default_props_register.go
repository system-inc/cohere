package react

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers this package's `sort-default-props` rule.
func init() {
	rule.Register(
		rule.Registration[SortDefaultPropertiesOptions]{
			Rule:   SortDefaultProperties,
			Decode: DecodeSortDefaultPropertiesOptions,
		},
	)
}
