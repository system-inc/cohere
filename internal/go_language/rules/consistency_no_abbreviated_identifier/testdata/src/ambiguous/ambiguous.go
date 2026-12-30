// Package ambiguous declares words whose letters the vocabulary cannot read one meaning from, each in the senses a
// census of the fix's renames found, beside a word with one meaning that the fix still renames.
package ambiguous

import (
	"os"
	"reflect"
)

// response stands in for an HTTP response, so the fixture loads no network package.
type response struct{ body string }

// `res` as a call's result, as an HTTP response, as a resource and as MakeMap's reserve size.
func sum(left int, right int) (res int) { // want `Identifier "res" should not be abbreviated\. Use "result", "response", "resource", "reserve" or "resolution", whichever it means, or a more descriptive name\.`
	return left + right
}

func read(resBody *response) string { // want `Identifier "resBody" should not be abbreviated\. Use "resultBody", "responseBody", "resourceBody", "reserveBody" or "resolutionBody", whichever it means\.`
	return resBody.body
}

func openRes(name string) (*os.File, error) { // want `Identifier "openRes" should not end with "Res"\. Use "openResult", "openResponse", "openResource", "openReserve" or "openResolution", whichever it means\.`
	return os.Open(name)
}

func makeTable(res int) map[string]int { // want `Identifier "res" should not be abbreviated\. Use "result", "response", "resource", "reserve" or "resolution", whichever it means, or a more descriptive name\.`
	return make(map[string]int, res)
}

// `ch` as a channel and as a character, and `dir` as a directory and as a channel's direction.
func walk(text string, outputDir string, channelDir reflect.ChanDir) int { // want `Identifier "outputDir" abbreviates "Dir"\. Use "outputDirectory" or "outputDirection", whichever it means\.` `Identifier "channelDir" abbreviates "Dir"\. Use "channelDirectory" or "channelDirection", whichever it means\.`
	ch := make(chan rune, len(text)) // want `Identifier "ch" should not be abbreviated\. Use "channel" or "character", whichever it means, or a more descriptive name\.`
	doneCh := make(chan bool, 1)     // want `Identifier "doneCh" abbreviates "Ch"\. Use "doneChannel" or "doneCharacter", whichever it means\.`
	for _, ch := range text {        // want `Identifier "ch" should not be abbreviated\. Use "channel" or "character", whichever it means, or a more descriptive name\.`
		_ = ch
	}
	doneCh <- true
	return len(ch) + len(outputDir) + int(channelDir)
}

// `Var` and `Vars` as JavaScript's var keyword, as a rule against it is named, and as variables. `vars` is judged as
// the whole name and as a prefix too (#1ykwdb9), asking as every form of it does, and `variables` spells it out.
type NoVar struct{} // want `Identifier "NoVar" abbreviates "Var"\. Use "Variable" for a variable, or a name saying it means JavaScript's var keyword\.`

func NoUnusedVars() {} // want `Identifier "NoUnusedVars" abbreviates "Vars"\. Use "Variables" for variables, or a name saying it means JavaScript's var keyword\.`

func theme() int {
	themeVars := map[string]string{} // want `Identifier "themeVars" abbreviates "Vars"\. Use "Variables" for variables, or a name saying it means JavaScript's var keyword\.`
	themeVarName := ""               // want `Identifier "themeVarName" abbreviates "Var"\. Use "Variable" for a variable, or a name saying it means JavaScript's var keyword\.`
	vars := 0                        // want `Identifier "vars" should not be abbreviated\. Use "Variables" for variables, or a name saying it means JavaScript's var keyword\.`
	varsCount := 0                   // want `Identifier "vars" should not be abbreviated\. Use "Variables" for variables, or a name saying it means JavaScript's var keyword\.`
	envVars := []string{}            // want `Identifier "envVars" abbreviates "Vars"\. Use "Variables" for variables, or a name saying it means JavaScript's var keyword\.`
	variables := 0
	return len(themeVars) + len(themeVarName) + vars + varsCount + len(envVars) + variables
}

// `pred` as a filter's predicate, where a block's predecessor, go/ir's sense, would be a confident wrong name.
func keep(values []int, pred func(int) bool) []int { // want `Identifier "pred" should not be abbreviated\. Use "predecessor" or "predicate", whichever it means, or a more descriptive name\.`
	var kept []int
	for _, value := range values {
		if pred(value) {
			kept = append(kept, value)
		}
	}
	return kept
}

// A word with one meaning, beside them: its rename runs, so a golden that kept every name above still compares.
func label() string {
	strValue := "label" // want `Identifier "strValue" should not be abbreviated\. Use "stringValue"\.`
	return strValue
}
