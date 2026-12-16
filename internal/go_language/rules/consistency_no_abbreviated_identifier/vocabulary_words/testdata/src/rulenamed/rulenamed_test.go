// Package rulenamed declares test functions named for registered rules, whose names are the registry's, beside the
// same words where they name no rule, and a rule's name beside an abbreviation of the test's own.
package rulenamed

import "testing"

// max-lines and no-var are registered rules, so their names in a test's name are the rules' and pass.
func TestMaxLinesOptions(test *testing.T) {}

func TestNoVarFires(test *testing.T) {}

// The words around the rule's name are the test's own, and judged.
func TestMaxLinesCfg(test *testing.T) {} // want `Identifier "TestMaxLinesCfg" abbreviates "Cfg"\.`

// No rule is named max-age, so `Max` here is the test's own word.
func TestMaxAgeIsKept(test *testing.T) {} // want `Identifier "TestMaxAgeIsKept" abbreviates "Max"\.`

// Only a test function is read for a rule's name: a helper beside it is judged whole.
func maxLinesOf(text string) int { return len(text) } // want `Identifier "maxLinesOf" should not be abbreviated\.`
