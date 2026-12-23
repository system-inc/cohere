package rules

import (
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// A fingerprinted rule's options hold only values nothing writes to once they are decoded. The walk's memo compares
// them whole while other workers judge files by them (rule.Bound.HasOptionsOf), so a compiled pattern, which writes to
// itself as it matches, or a map a rule fills as it goes would be read and written at once (#6ytze9x).
func TestAFingerprintedRulesOptionsHoldOnlyPlainValues(test *testing.T) {
	test.Parallel()
	read := 0
	for _, entry := range registry.All() {
		if !entry.HasProgramFingerprint {
			continue
		}
		read++
		options := reflect.ValueOf(entry.Unconfigured).FieldByName("options").Elem().Type()
		if at, kind := firstWritableKind(options, map[reflect.Type]bool{}); kind != reflect.Invalid {
			test.Errorf("%s: its options%s are a %s, which may be written to while they are compared",
				entry.Name, at, kind)
		}
	}
	if read == 0 {
		test.Fatal("no registered rule has a program fingerprint, so no options were read")
	}
}

// The check above finds a pattern, a map or a function wherever options hold one, and passes the plain kinds.
func TestTheOptionsCheckFindsWhatMayBeWrittenTo(test *testing.T) {
	test.Parallel()
	type inner struct{ Kinds map[string]bool }
	type nested struct{ Rows []inner }
	type pointed struct{ Pattern *string }
	type called struct{ Accept func(string) bool }
	type plain struct {
		Names  []string
		Count  int
		Strict bool
	}
	for name, row := range map[string]struct {
		options any
		want    reflect.Kind
	}{
		"a map in a list": {nested{}, reflect.Map},
		"a pointer":       {pointed{}, reflect.Pointer},
		"a function":      {called{}, reflect.Func},
		"plain values":    {plain{}, reflect.Invalid},
	} {
		if _, kind := firstWritableKind(reflect.TypeOf(row.options), map[reflect.Type]bool{}); kind != row.want {
			test.Errorf("%s: found %s, want %s", name, kind, row.want)
		}
	}
}

// firstWritableKind is the first part of a type that may be written to through a value already handed out, and where
// it sits, reflect.Invalid when there is none. A list's elements may be too, and no rule does, since options are read
// only.
//
// Mutates: seen gains each type read, so a type that holds itself ends
func firstWritableKind(each reflect.Type, seen map[reflect.Type]bool) (at string, kind reflect.Kind) {
	if seen[each] {
		return "", reflect.Invalid
	}
	seen[each] = true
	switch each.Kind() {
	case reflect.Struct:
		for index := range each.NumField() {
			if at, kind := firstWritableKind(each.Field(index).Type, seen); kind != reflect.Invalid {
				return "." + each.Field(index).Name + at, kind
			}
		}
	case reflect.Slice, reflect.Array:
		at, kind := firstWritableKind(each.Elem(), seen)
		return "[]" + at, kind
	case reflect.Map, reflect.Pointer, reflect.Func, reflect.Interface, reflect.Chan, reflect.UnsafePointer:
		return "", each.Kind()
	}
	return "", reflect.Invalid
}
