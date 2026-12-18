// Package comparisonwords declares `gt`, `gte` and `lt` as a whole name, a prefix, a suffix and a segment, beside a
// dependency's Gt, Gte and Lt called, which are the dependency's spellings, and words that hold the same letters.
package comparisonwords

import "query"

func gt(left int, right int) bool { // want `Identifier "gt" should not be abbreviated\. Use "greaterThan" or a more descriptive name\.`
	return left > right
}

func whereGteValue(column string) bool { // want `Identifier "whereGteValue" abbreviates "Gte"\. Use "whereGreaterThanOrEqualValue"\.`
	return query.Gte(column, 1)
}

func matches(column string) bool {
	return query.Gt(column, 1) && query.Lt(column, 9) && gt(1, 0)
}

type window struct {
	ltValue              int  // want `Identifier "ltValue" should not be abbreviated\. Use "lessThanValue"\.`
	isGt                 bool // want `Identifier "isGt" should not end with "Gt"\. Use "isGreaterThan"\.`
	greaterThan          int
	isGreaterThanOrEqual bool
	lessThan             int
	alternate            bool
	lightFilter          bool
	productGtin          string
	lte                  bool
	isLte                bool
}
