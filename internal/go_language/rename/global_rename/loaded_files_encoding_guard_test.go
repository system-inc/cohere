package global_rename

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// encodedFixture marshals a struct straight to json and another through a wrapper that takes any, and prints
// both, so a run before and after a rename shows whether the keys held.
var encodedFixture = map[string]string{
	"internal/a/a.go": `package a

import "encoding/json"

type Payload struct {
	UserID string
	Name   string ` + "`json:\"name\"`" + `
}

type Wrapped struct {
	GroupID string
}

func Encode(payload Payload) ([]byte, error) { return json.Marshal(payload) }

func write(value any) []byte {
	encoded, _ := json.Marshal(value)
	return encoded
}

func EncodeWrapped() []byte { return write(Wrapped{GroupID: "g"}) }
`,
	"cmd/show/main.go": `package main

import (
	"fmt"

	"fixture/internal/a"
)

func main() {
	encoded, _ := a.Encode(a.Payload{UserID: "u", Name: "n"})
	fmt.Println(string(encoded))
	fmt.Println(string(a.EncodeWrapped()))
}
`,
}

func runShow(test *testing.T, fixture fixture) string {
	test.Helper()
	command := exec.Command("go", "run", "./cmd/show")
	command.Dir = build_inputs.OutsideModule(test, fixture.root)
	output, runError := command.CombinedOutput()
	if runError != nil {
		test.Fatalf("go run: %v\n%s", runError, output)
	}
	return string(output)
}

func TestEncodedFieldRefusedUntagged(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, encodedFixture)
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "UserID", Kind: KindField, NewName: "UserId"},
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{})
	requireRefused(test, result, "UserID", "encoding guard")
	requireRefused(test, result, "GroupID", "encoding guard")
	if len(result.EncodedFields) != 2 {
		test.Fatalf("encoded fields reported: %+v", result.EncodedFields)
	}
}

func TestEncodedFieldTaggedKeepsItsKey(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, encodedFixture)
	before := runShow(test, fixture)
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "UserID", Kind: KindField, NewName: "UserId"},
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{TagEncodedFields: true})
	requireAccepted(test, result, 2)
	if len(result.TagEdits) != 2 {
		test.Fatalf("tag edits: %+v", result.TagEdits)
	}
	applyClean(test, fixture, loaded, result)
	source := fixture.read(test, "internal/a/a.go")
	if !strings.Contains(source, "UserId string `json:\"UserID\"`") ||
		!strings.Contains(source, "GroupId string `json:\"GroupID\"`") {
		test.Fatalf("tags not added:\n%s", source)
	}
	if after := runShow(test, fixture); after != before {
		test.Fatalf("the encoded output changed:\nbefore %safter  %s", before, after)
	}
	if !strings.Contains(before, `"UserID":"u"`) || !strings.Contains(before, `"GroupID":"g"`) {
		test.Fatalf("the fixture does not encode what it should: %s", before)
	}
}

func TestEncodedThroughFunctionFieldAndResultRefused(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": `package a

import "encoding/gob"
import "bytes"

type Pass struct{ Export func(fact any) }

type store struct{ facts map[string]any }

func (current *store) export(fact any) { current.facts["x"] = fact }

func (current *store) encode() []byte {
	var buffer bytes.Buffer
	for _, fact := range current.facts {
		_ = gob.NewEncoder(&buffer).Encode(fact)
	}
	return buffer.Bytes()
}

type Fact struct{ ReportID string }

type Result struct{ OwnerURL string }

func build() (any, error) { return Result{OwnerURL: "u"}, nil }

func Run() []byte {
	current := &store{facts: map[string]any{}}
	pass := Pass{Export: current.export}
	pass.Export(&Fact{ReportID: "r"})
	built, _ := build()
	_ = gob.NewEncoder(&bytes.Buffer{}).Encode(built)
	return current.encode()
}
`,
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "ReportID", Kind: KindField, NewName: "ReportId"},
		target{PackageSuffix: "internal/a", Name: "OwnerURL", Kind: KindField, NewName: "OwnerUrl"},
	), Options{TagEncodedFields: true})
	requireRefused(test, result, "ReportID", "encoding guard")
	requireRefused(test, result, "OwnerURL", "encoding guard")
}

// A reflect call reads a Go name only where its package reads one through reflect. Here package a asks reflect
// only whether a value is nil, so a's field is renamed; package b reads a field's name, so b's is refused.
func TestReflectWithoutNamesLeavesFieldsRenamable(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": `package a

import "reflect"

type Record struct{ GroupID *string }

func isNil(value any) bool {
	reflected := reflect.ValueOf(value)
	return reflected.Kind() == reflect.Pointer && reflected.IsNil()
}

func Empty(record Record) bool { return isNil(record) || isNil(record.GroupID) }
`,
		"internal/b/b.go": `package b

import "reflect"

type Record struct{ OwnerID string }

func FirstField(record Record) string { return reflect.TypeOf(record).Field(0).Name }
`,
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
		target{PackageSuffix: "internal/b", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
	), Options{})
	requireRefused(test, result, "OwnerID", "encoding guard")
	requireAccepted(test, result, 1)
	applyClean(test, fixture, loaded, result)
	if source := fixture.read(
		test,
		"internal/a/a.go",
	); !strings.Contains(source, "type Record struct{ GroupId *string }") {
		test.Fatalf("a.go not renamed:\n%s", source)
	}
}

// A reflect.Type handed to another package may have its names read there, out of sight, so the package that
// hands it on counts as reading names.
func TestReflectHandedToAnotherPackageReadsNames(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/describe/describe.go": `package describe

import "reflect"

func Name(goType reflect.Type) string { return goType.Field(0).Name }
`,
		"internal/a/a.go": `package a

import (
	"reflect"

	"fixture/internal/describe"
)

type Record struct{ GroupID string }

func First(record Record) string { return describe.Name(reflect.TypeOf(record)) }
`,
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(
		test,
		loaded,
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{})
	requireRefused(test, result, "GroupID", "encoding guard")
}

// typeNameCase is one shape of code a type's values reach, and whether it reads the type's name.
type typeNameCase struct {
	name    string
	source  string
	refused bool
}

// A type's name is read only by what reads a type's name: reflect.Type's Name or String, reflect values leaving
// for code the workspace does not hold, fmt's %T and %#v, gob.Register. Walking a type's fields through reflect,
// even handing the fields' types out of the package, and encoding it to json or gob, read no type's name.
func TestTypeNameGuardRefusesOnlyWhatReadsATypesName(test *testing.T) {
	test.Parallel()
	cases := []typeNameCase{
		{name: "fields walked, their types handed out", refused: false, source: `package a

import (
	"encoding/gob"
	"encoding/json"
	"io"
	"reflect"
)

type rawConfig struct {
	Rules map[string]int ` + "`json:\"rules\"`" + `
}

type Field struct {
	Name string
	Type reflect.Type
}

// Fields lists the struct's fields by their tags.
func Fields() []Field {
	var fields []Field
	structType := reflect.TypeOf(rawConfig{})
	for index := 0; index < structType.NumField(); index++ {
		field := structType.Field(index)
		fields = append(fields, Field{Name: field.Tag.Get("json"), Type: field.Type})
	}
	return fields
}

func Encode(writer io.Writer) error {
	if encodeError := json.NewEncoder(writer).Encode(rawConfig{}); encodeError != nil {
		return encodeError
	}
	return gob.NewEncoder(writer).Encode(rawConfig{})
}
`},
		{name: "reflect.Type's Name", refused: true, source: `package a

import "reflect"

type rawConfig struct{ Rules int }

func Name() string { return describe(reflect.TypeOf(rawConfig{})) }

func describe(goType reflect.Type) string {
	for goType.Kind() == reflect.Pointer {
		goType = goType.Elem()
	}
	return goType.Name()
}
`},
		{name: "reflect.TypeFor's String", refused: true, source: `package a

import "reflect"

type rawConfig struct{ Rules int }

func Name() string { return reflect.TypeFor[*rawConfig]().String() }
`},
		{name: "a reflect.Type printed", refused: true, source: `package a

import (
	"fmt"
	"reflect"
)

type rawConfig struct{ Rules int }

func Name() string { return fmt.Sprint(reflect.TypeOf(rawConfig{})) }
`},
		{name: "a reflect.Type kept in a map and read later", refused: true, source: `package a

import "reflect"

type rawConfig struct{ Rules int }

func Names() []string {
	seen := map[reflect.Type]bool{}
	seen[reflect.TypeOf(rawConfig{})] = true
	var names []string
	for goType := range seen {
		names = append(names, goType.Name())
	}
	return names
}
`},
		{name: "fmt's %T", refused: true, source: `package a

import "fmt"

type rawConfig struct{ Rules int }

func Describe() error { return fmt.Errorf("cannot use %d of %T", 1, rawConfig{}) }
`},
		{name: "fmt's %#v through an interface", refused: true, source: `package a

import "fmt"

type rawConfig struct{ Rules int }

func Describe() string {
	var held any = rawConfig{}
	return fmt.Sprintf("%#v", held)
}
`},
		{name: "fmt's %v and %+v", refused: false, source: `package a

import "fmt"

type rawConfig struct{ Rules int }

func Describe() string { return fmt.Sprintf("%v %+v %T", rawConfig{}, rawConfig{}, 1) }
`},
		{name: "a format that is no constant", refused: true, source: `package a

import "fmt"

type rawConfig struct{ Rules int }

func describe(format string, arguments ...any) string { return fmt.Sprintf(format, arguments...) }

func Describe() string { return describe("%v", rawConfig{}) }
`},
		{name: "gob.Register", refused: true, source: `package a

import "encoding/gob"

type rawConfig struct{ Rules int }

func init() { gob.Register(rawConfig{}) }
`},
	}
	for _, each := range cases {
		fixture := newFixture(test, map[string]string{"internal/a/a.go": each.source})
		loaded := fixture.load(test)
		result := Plan(loaded, propose(
			test,
			loaded,
			target{PackageSuffix: "internal/a", Name: "rawConfig", Kind: KindType, NewName: "rawConfiguration"},
		), Options{})
		if !each.refused {
			if len(result.Accepted) != 1 {
				test.Fatalf("%s: refused, want renamed: %+v", each.name, result.Rejections)
			}
			applyClean(test, fixture, loaded, result)
			continue
		}
		if len(result.Accepted) != 0 {
			test.Fatalf("%s: renamed, want refused", each.name)
		}
		requireRefused(test, result, "rawConfig", "encoding guard")
	}
}

// A reflect value of a type a value holds, reached through Field, reads the held type's name and not the holder's:
// the holder is renamed and the held type keeps its name.
func TestHeldTypeNameReadRefusesOnlyTheHeldType(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": `package a

import "reflect"

type ruleValue struct{ Level int }

type rawConfig struct{ Rules []ruleValue }

func FieldTypeNames() []string {
	structType := reflect.TypeOf(rawConfig{})
	var names []string
	for index := range structType.NumField() {
		names = append(names, structType.Field(index).Type.Elem().Name())
	}
	return names
}
`,
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "rawConfig", Kind: KindType, NewName: "rawConfiguration"},
		target{PackageSuffix: "internal/a", Name: "ruleValue", Kind: KindType, NewName: "ruleSetting"},
	), Options{})
	requireAccepted(test, result, 1)
	if result.Accepted[0].OldName != "rawConfig" {
		test.Fatalf("accepted %+v, want the holder", result.Accepted)
	}
	requireRefused(test, result, "ruleValue", "encoding guard")
	applyClean(test, fixture, loaded, result)
}

func TestFormatTypeNameOperands(test *testing.T) {
	test.Parallel()
	for format, want := range map[string]map[int]encoder{
		"%d of %T":        {1: encoderFormatType},
		"%#v and %v":      {0: encoderFormatGoSyntax},
		"%*d %T":          {2: encoderFormatType},
		"%[2]T %[1]v":     {1: encoderFormatType},
		"100%% %T":        {0: encoderFormatType},
		"%-8s|%+v|%x":     {},
		"%.*f then %#v":   {2: encoderFormatGoSyntax},
		"%[1]T is %#[1]v": {0: encoderFormatType | encoderFormatGoSyntax},
	} {
		got := formatTypeNameOperands(format)
		if len(got) != len(want) {
			test.Fatalf("%q: got %v, want %v", format, got, want)
		}
		for operand, set := range want {
			if got[operand] != set {
				test.Fatalf("%q: got %v, want %v", format, got, want)
			}
		}
	}
}
