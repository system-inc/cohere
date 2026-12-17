package high_level_intermediate_representation

// CompilerBailoutCategory is why the compiler gave up: upstream's error category, or its opt-out.
type CompilerBailoutCategory uint8

const (
	// CompilerBailoutCategoryTodo is a construct upstream's compiler has not implemented, upstream's
	// `Todo` category.
	CompilerBailoutCategoryTodo CompilerBailoutCategory = iota + 1
	// CompilerBailoutCategorySuppression is an ESLint or Flow suppression of a React rule, upstream's
	// `Suppression` category.
	CompilerBailoutCategorySuppression
	// CompilerBailoutCategoryOptOut is a `'use no memo'` or `'use no forget'` directive. Upstream logs
	// it as a skip rather than an error, and the function is not compiled either way.
	CompilerBailoutCategoryOptOut
)

func (category CompilerBailoutCategory) String() string {
	switch category {
	case CompilerBailoutCategoryTodo:
		return "Todo"
	case CompilerBailoutCategorySuppression:
		return "Suppression"
	case CompilerBailoutCategoryOptOut:
		return "OptOut"
	default:
		return "Unknown"
	}
}
