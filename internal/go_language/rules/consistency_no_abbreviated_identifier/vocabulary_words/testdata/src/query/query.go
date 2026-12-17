// Package query stands in for a package we do not own, whose comparisons are named `Gt`, `Gte` and `Lt`, as a query
// builder's are. The rule is not run over it: its names are the ones comparisonwords must be allowed to call.
package query

// Gt is the dependency's own function, so a call of it declares nothing.
func Gt(column string, value int) bool {
	return column != "" && value > 0
}

// Gte is the dependency's own function, as Gt is.
func Gte(column string, value int) bool {
	return column != "" && value >= 0
}

// Lt is the dependency's own function, as Gt is.
func Lt(column string, value int) bool {
	return column != "" && value < 0
}
