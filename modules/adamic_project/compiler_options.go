package adamic_project

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/system-inc/cohere/modules/jsonc"
)

// FixedCompilerOptions are the compiler options the language fixes, for each host, as the JSON values a
// tsconfig.json holds. A project sets none of them: it may repeat one at its fixed value, and anything else
// is refused. The two hosts differ only in types, the ambient declarations a program compiles against:
// none under standalone, Node's under node.
//
// It is data rather than code so the Adamic compiler can pin its own options to it field for field. It is
// read, never written: CompilerOptions hands out a copy.
var FixedCompilerOptions = map[Host]map[string]any{
	HostStandalone: {
		"strict":                     true,
		"noUncheckedIndexedAccess":   true,
		"exactOptionalPropertyTypes": true,
		"verbatimModuleSyntax":       true,
		"allowImportingTsExtensions": true,
		"noEmit":                     true,
		"erasableSyntaxOnly":         false,
		"module":                     "esnext",
		"moduleDetection":            "force",
		"moduleResolution":           "bundler",
		"target":                     "es2024",
		"lib":                        []any{"es2024"},
		"types":                      []any{},
	},
	HostNode: {
		"strict":                     true,
		"noUncheckedIndexedAccess":   true,
		"exactOptionalPropertyTypes": true,
		"verbatimModuleSyntax":       true,
		"allowImportingTsExtensions": true,
		"noEmit":                     true,
		"erasableSyntaxOnly":         false,
		"module":                     "esnext",
		"moduleDetection":            "force",
		"moduleResolution":           "bundler",
		"target":                     "es2024",
		"lib":                        []any{"es2024"},
		"types":                      []any{"node"},
	},
}

// checkCompilerOptions refuses a project's compilerOptions unless each is a fixed option at its fixed value
// for the host. The options are read in sorted order, so when several are wrong the one refused is the same
// every time.
func checkCompilerOptions(contents json.RawMessage, host Host) error {
	options, membersError := jsonc.ObjectMembers(contents, "compilerOptions")
	if membersError != nil {
		return fmt.Errorf("%s: %w", FileName, membersError)
	}
	for _, name := range slices.Sorted(maps.Keys(options)) {
		fixed, isFixed := FixedCompilerOptions[host][name]
		if !isFixed {
			return fmt.Errorf(
				"%s: %s is not an Adamic option; the language fixes every compiler option",
				FileName,
				name,
			)
		}
		//cohere:ignore consistency-no-any a project may give an option a value of any JSON type, refused below
		var given any
		if unmarshalError := json.Unmarshal(options[name], &given); unmarshalError != nil {
			return fmt.Errorf("%s: compilerOptions: %s: %w", FileName, name, unmarshalError)
		}
		if !sameOptionValue(fixed, given) {
			fixedJson, marshalError := json.Marshal(fixed)
			if marshalError != nil {
				// Invariant: the table holds only booleans, strings and arrays of strings, which always marshal.
				panic(marshalError)
			}
			return fmt.Errorf("%s: %s is fixed by the language at %s; remove it", FileName, name, fixedJson)
		}
	}
	return nil
}

// sameOptionValue is whether a value a project gives an option is the fixed one. Strings, alone or in an
// array like lib's and types', compare without case, since TypeScript reads ESNext as esnext.
//
//cohere:ignore consistency-no-any both are JSON values as encoding/json decodes them, of whichever type the file gave
func sameOptionValue(fixed any, given any) bool {
	switch fixedValue := fixed.(type) {
	case bool:
		givenValue, isBool := given.(bool)
		return isBool && givenValue == fixedValue
	case string:
		givenValue, isString := given.(string)
		return isString && strings.EqualFold(givenValue, fixedValue)
	case []any:
		givenValues, isArray := given.([]any)
		if !isArray || len(givenValues) != len(fixedValue) {
			return false
		}
		for index := range fixedValue {
			if !sameOptionValue(fixedValue[index], givenValues[index]) {
				return false
			}
		}
		return true
	}
	return false
}
