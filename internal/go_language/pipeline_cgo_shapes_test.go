package go_language

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules"
)

// cgoShape is a file that imports "C", and stand, the declarations of a plain Go package that stands in for C: each
// name of C's the file uses, opening with a capital.
type cgoShape struct {
	name   string
	source string
	stand  string

	// finding is one the shape is there for, as cgoFindings gives it: its author's own, or one only the cgo tool's text
	// would make.
	finding    string
	isReported bool

	// goVersion is the language version of the module, the fixture's own where it is empty.
	goVersion string
}

// nameOfCsOwn is a name of C's as a file writes it.
var nameOfCsOwn = regexp.MustCompile(`\bC\.([\pL\pN_]+)`)

// callingGo is text with each name of C's as one of the stand-in package's, which is as long.
func callingGo(text string) string {
	return nameOfCsOwn.ReplaceAllStringFunc(text, func(named string) string {
		first, rest, _ := strings.Cut(named, ".")
		return strings.ToLower(first) + "." + strings.ToUpper(rest[:1]) + rest[1:]
	})
}

// twin is the shape's file with the stand-in package in C's place, line for line and column for column. The C above the
// import, which Go would read as prose, is a line of prose.
func (shape cgoShape) twin() string {
	lines := strings.Split(callingGo(shape.source), "\n")
	importLine := slices.Index(lines, `import "C"`)
	for line := importLine - 1; line >= 0 && strings.HasPrefix(lines[line], "//"); line-- {
		lines[line] = "// It stands in for C."
	}
	lines[importLine] = `import "example.com/native/c"`
	return strings.Join(lines, "\n")
}

// judged are the findings of a run of every rule over native.go holding source, each with its place, its end and its
// message, less those that start at one of startsOfC, a place as `line:column`. It fails where the run could not read
// the file.
func (shape cgoShape) judged(
	test *testing.T,
	source string,
	files map[string]string,
	startsOfC map[string]bool,
) []string {
	test.Helper()
	written := map[string]string{}
	maps.Copy(written, files)
	if shape.goVersion != "" {
		written["go.mod"] = "module example.com/native\n\ngo " + shape.goVersion + "\n"
	}
	root := cgoModule(test, source, written)
	_, stream, notes, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache", "--host-build-only")
	if !strings.Contains(stream, `"complete":true`) {
		test.Errorf("the run is not whole: crashes %v, and it says %s", lintRecordOf(test, stream).Crashes, notes)
	}
	found := []string{}
	for _, finding := range findingRecords(test, stream) {
		place := fmt.Sprintf("%d:%d", finding.Line, finding.Column)
		if filepath.Base(finding.File) != "native.go" || startsOfC[place] {
			continue
		}
		message := strings.ReplaceAll(callingGo(finding.Message), "example.com/native/c.", "c.")
		found = append(found, fmt.Sprintf("native.go:%s-%d:%d %s: %s", place, finding.EndLine, finding.EndColumn,
			finding.Rule, message))
	}
	slices.Sort(found)
	return found
}

// A file that calls C is judged as the same file calling a plain Go package of the same names and types: every rule
// there is finds the same in both, at the same places and in the same words, but for what starts at a name of C's,
// which no rule is heard on. So whatever the cgo tool does to a file, a rule that finds more for it, or less, or
// somewhere else, fails here without a word about that rule (#w2xpvh4).
//
// One difference is left on purpose and is no shape here: a struct type of C's is this package's own to a rule that
// asks whose it is, since the cgo tool declares it here, so `composites` leaves `[]C.point{{0, 0}}` alone and S1016
// offers to convert one. go vet and staticcheck answer the same.
//
// Each shape names one finding it is there for too, which its twin has or has not alike, so no shape passes by both
// runs finding nothing.
func TestAFileReadsTheSameCallingGoInPlaceOfC(test *testing.T) {
	test.Parallel()
	for _, shape := range []cgoShape{
		{name: "an operator that opens an argument of a wrapped call", source: `// Package native calls C.
package native

// static void copy_text(void *to, const char *from) {}
import "C"

import "unsafe"

// Copy hands C both.
func Copy(handle unsafe.Pointer, text []byte) {
	C.copy_text(handle, (*C.char)(unsafe.Pointer(&text[0])))
}
`, stand: `func Copy_text(to unsafe.Pointer, from *Char) { asked++ }
type Char int8`,
			finding: "native.go:11:22 cohere-go/concurrency-require-escape-hatch-reason", isReported: true},
		{name: "text after a wrapped call", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import "unsafe"

// Check asks C, then judges value.
func Check(pointer unsafe.Pointer, value int, ok bool) bool {
	return C.check(pointer) == 1 || value == value && ok || value == 1
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:11:34 cohere-go/SA4000", isReported: true},
		{name: "an if whose condition names C", source: `// Package native calls C.
package native

// #define WIDE 1
import "C"

// IsWide compares value with C's.
func IsWide(value int) bool {
	if value == int(C.WIDE) {
		return true
	}
	return false
}
`, stand: `const WIDE = 1`,
			finding: "native.go:9:2 cohere-go/S1008", isReported: true},
		{name: "a cgo file its author's generator wrote", source: `// Code generated by bindings. DO NOT EDIT.

// Package native calls C.
package native

// #include <stdlib.h>
import "C"

// Absolute is C's abs.
func Absolute(value int) int { return int(C.abs(C.int(value))) }

// Positive says value is above zero.
func Positive(value int) bool {
	if value > 0 {
		return true
	}
	return false
}
`, stand: `func Abs(value Int) Int { asked++; return value }
type Int int32`,
			finding: "native.go:14:2 cohere-go/S1008", isReported: false},
		{name: "a reason inside a wrapped call's parentheses", source: `// Package native calls C.
package native

// #include <stdlib.h>
import "C"

import "unsafe"

// Free gives text back.
func Free(text *C.char) {
	C.free(
		// Unsafe: C.CString allocated it, so C may free it.
		unsafe.Pointer(text),
	)
}
`, stand: `type Char int8
func Free(pointer unsafe.Pointer) { asked++ }`,
			finding: "native.go:13:3 cohere-go/concurrency-require-escape-hatch-reason", isReported: false},
		{name: "text between a wrapped call and a later name of C's", source: `// Package native calls C.
package native

// #include <stdlib.h>
// static int check(void *pointer) { return pointer != 0; }
import "C"

import "unsafe"

// Check asks C twice.
func Check(pointer unsafe.Pointer, value int) bool {
	return C.check(pointer) == 1 || value == value || C.abs(1) == 1
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
func Abs(value Int) Int { asked++; return value }
type Int int32`,
			finding: "native.go:12:34 cohere-go/SA4000", isReported: true},
		{name: "a line of an argument below comments", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import (
	"fmt"
	"unsafe"
)

type pair struct{ head, tail string }

// Taken is what C says of a pair.
var Taken = C.take(unsafe.Pointer(&pair{
	// The head holds a number, so its verb is right,
	// and nothing is wrong with it.
	head: fmt.Sprintf("a %d", 1),
	tail: fmt.Sprintf("b %s", 1),
}))
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:19:23 cohere-go/printf", isReported: true},
		{name: "text below a //line directive of the author's", source: `// Package native calls C.
package native

// #include <stdlib.h>
import "C"

import "fmt"

// Absolute is C's abs.
func Absolute(value int) int { return int(C.abs(C.int(value))) }

//line grammar.y:40
func Planted() error {
	return fmt.Errorf("freed %s", 1)
}
`, stand: `func Abs(value Int) Int { asked++; return value }
type Int int32`,
			finding: "native.go:14:27 cohere-go/printf", isReported: true},
		{name: "text below a directive that names a line ending alike", source: `// Package native calls C.
package native

// #include <stdlib.h>
import "C"

import "fmt"

// Absolute is C's abs.
func Absolute(value int) int { println("freed %s", 1); return int(C.abs(C.int(value))) }

//line grammar.y:9
func Planted() error {
	return fmt.Errorf("freed %s", 1)
}
`, stand: `func Abs(value Int) Int { asked++; return value }
type Int int32`,
			finding: "native.go:14:27 cohere-go/printf", isReported: true},
		{name: "a literal's body that only a comment fills", source: `// Package native calls C.
package native

// static void visit(void *value) {}
import "C"

import "unsafe"

type visitor struct{ then func() }

// Visit hands C a visitor.
func Visit() {
	C.visit(unsafe.Pointer(&visitor{then: func() {
		// Nothing follows a visit.
	}}))
}
`, stand: `func Visit(value unsafe.Pointer) { asked++ }`,
			finding: "native.go:13:40 cohere-go/consistency-no-empty-function", isReported: false},
		{name: "a zero compared with zero by the author", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take is always asked.
func Take(value [2]int) bool {
	return C.take(unsafe.Pointer(&value[0])) == 1 || 0 == 0
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:11:51 cohere-go/SA4000", isReported: true},
		{name: "a zero the tool compares with zero", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take hands C value's address.
func Take(value *int) bool {
	copied := *value
	return C.take(unsafe.Pointer(&copied)) == 1
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:12:39 cohere-go/SA4000", isReported: false},
		{name: "an address of a parameter's element", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take hands C the bytes of text.
func Take(text []byte) bool {
	return C.take(unsafe.Pointer(&text[0])) == 1
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:11:32 cohere-go/consistency-no-parameter-reassignment", isReported: false},
		{name: "a zero handed to a wrapped call", source: `// Package native calls C.
package native

// static int count(void *value, int size) { return value != 0 && size; }
import "C"

import "unsafe"

// Take hands C pointer and no count.
func Take(pointer unsafe.Pointer) bool {
	return C.count(pointer, 0) == 1
}
`, stand: `func Count(value unsafe.Pointer, size Int) Int { asked++; return size }
type Int int32`,
			finding: "native.go:11:25 cohere-go/consistency-no-undefined-initializer", isReported: false},
		{name: "a lock behind an address handed to C", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import (
	"sync"
	"unsafe"
)

// Take hands C the first lock.
func Take(locks *[2]sync.Mutex) bool {
	return C.take(unsafe.Pointer(&(*locks)[0])) == 1
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:14:33 cohere-go/copylocks", isReported: false},
		{name: "a reason on its own line in a wrapped call that gives a value", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take hands C the bytes of text.
func Take(text []byte) {
	C.take(
		// Unsafe: C reads the first byte and keeps nothing.
		unsafe.Pointer(&text[0]),
	)
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:13:3 cohere-go/concurrency-require-escape-hatch-reason", isReported: false},
		{name: "a reason on the line below a type of C's", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take hands C the bytes of text.
func Take(text []byte) unsafe.Pointer {
	if len(text) > 1 {
		if len(text) > 2 {
			if len(text) > 3 {
				var value C.int
				// Unsafe: value outlives the call.
				return unsafe.Pointer(&value)
			}
		}
	}
	return nil
}
`, stand: `type Int int32`,
			finding: "native.go:16:12 cohere-go/concurrency-require-escape-hatch-reason", isReported: false},
		{name: "a reason after a conversion to a type of C's", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// First is text's first byte, for C.
func First(text []byte) *C.char {
	var first = unsafe.Pointer(&text[0]) // Unsafe: C reads one byte.

	return (*C.char)(first) // Unsafe: a byte is a char.
}

// Size is C's.
var Size C.int // Invariant: C sets it once.
`, stand: `type Char int8
type Int int32`,
			finding: "native.go:11:14 cohere-go/concurrency-require-escape-hatch-reason", isReported: false},
		{name: "an escape hatch inside another", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Take hands C the first byte behind pointer.
func Take(pointer unsafe.Pointer) {
	C.take(unsafe.Pointer(&(*[4]byte)(pointer)[0]))
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:11:25 cohere-go/concurrency-require-escape-hatch-reason", isReported: false},
		{name: "an escape hatch inside a value whose address is taken", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

type pair struct{ address uintptr }

// Take hands C where other is.
func Take(other *int) {
	C.take(unsafe.Pointer(&pair{address: uintptr(unsafe.Pointer(other))}))
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:13:9 cohere-go/concurrency-require-escape-hatch-reason", isReported: true},
		{name: "a write into a buffer handed to C", source: `// Package native calls C.
package native

// static int take(void *value) { return value != 0; }
import "C"

import "unsafe"

// Fill writes one byte and hands the buffer to C.
func Fill(buffer []byte) {
	buffer[0] = 1
	C.take(unsafe.Pointer(&buffer[0]))
}
`, stand: `func Take(value unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:11:2 cohere-go/correctness-no-caller-data-mutation", isReported: true},
		{name: "a time read where a call is deferred", source: `// Package native calls C.
package native

// static void finish(void *handle, long elapsed) {}
import "C"

import (
	"time"
	"unsafe"
)

// Finish tells C how long the work took.
func Finish(handle unsafe.Pointer, start time.Time) {
	defer C.finish(handle, C.long(time.Since(start)))
}
`, stand: `func Finish(handle unsafe.Pointer, elapsed Long) { asked++ }
type Long int64`,
			finding: "native.go:14:32 cohere-go/defers", isReported: true},
		{name: "an alias of a field handed to C", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import "unsafe"

type holder struct{ pointer unsafe.Pointer }

// Check asks C about what held holds.
func Check(held holder) bool {
	pointer := held.pointer
	return C.check(pointer) == 1
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:13:2 cohere-go/consistency-no-property-alias", isReported: true},
		{name: "a value assigned again before C is handed it, in a loop", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import "unsafe"

// Last asks C about each pointer.
func Last(pointers []unsafe.Pointer) bool {
	var last unsafe.Pointer
	answered := false
	for _, pointer := range pointers {
		last = pointers[0]
		last = pointer
		answered = C.check(last) == 1
	}
	return answered
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:14:3 cohere-go/SA4006", isReported: true},
		{name: "a call started in a loop, before each turn had its own variable", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import "unsafe"

// Each asks C about each pointer at once.
func Each(pointers []unsafe.Pointer) {
	for _, pointer := range pointers {
		go C.check(pointer)
	}
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:12:14 cohere-go/loopclosure", isReported: false, goVersion: "1.21"},
		{name: "an end that a type of C's would pass", source: `// Package native calls C.
package native

// typedef int count;
import "C"

// Next is C's zero, after a count nothing reads.
func Next(start []int) C.int {
	i := start[0]
	var value C.int
	i++
	return value
}
`, stand: `type Int int32`,
			finding: "native.go:11:2 cohere-go/SA4006", isReported: true},
		{name: "a call in an argument of another", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import (
	"fmt"
	"unsafe"
)

// Both asks C about what C says of pointer.
func Both(pointer unsafe.Pointer, text []byte) bool {
	return C.check(unsafe.Pointer(&[]C.int{C.check(pointer), C.int(len(fmt.Sprintf("%s", 1)))}[0])) == 1
}
`, stand: `func Check(pointer unsafe.Pointer) Int { asked++; return Int(asked) }
type Int int32`,
			finding: "native.go:14:82 cohere-go/printf", isReported: true},
		{name: "a slice, a copy and parentheses in arguments", source: `// Package native calls C.
package native

// static int fill(void *to, void *from, int size) { return to == from && size; }
import "C"

import (
	"fmt"
	"unsafe"
)

// Fill hands C a slice, and a copy of value.
func Fill(numbers []C.int, value C.int) string {
	C.fill(unsafe.Pointer(&(numbers[1:])[0]), unsafe.Pointer(&value), (C.int)(len(numbers)))
	return fmt.Sprintf("%s", int(value))
}
`, stand: `func Fill(to unsafe.Pointer, from unsafe.Pointer, size Int) Int { asked++; return size }
type Int int32`,
			finding: "native.go:15:22 cohere-go/printf", isReported: true},
		{name: "a name of C's that is not ASCII", source: `// Package native calls C.
package native

// enum { größe = 3 };
import "C"

import "fmt"

// Size is C's.
const Size = C.größe

// Print prints it.
func Print() { fmt.Printf("%s", Size) }
`, stand: `const Größe = 3`,
			finding: "native.go:13:28 cohere-go/printf", isReported: true},
		{name: "a function that gives no result, in parentheses", source: `// Package native calls C.
package native

// static void visit(void *value) {}
import "C"

import "unsafe"

type visitor struct{ then func() }

// Visit hands C a visitor.
func Visit() {
	C.visit(unsafe.Pointer(&visitor{then: func() () { println("then"); ; }}))
}
`, stand: `func Visit(value unsafe.Pointer) { asked++ }`,
			finding: "native.go:1:1 cohere-go/consistency-require-formatting", isReported: false},
		{name: "a call that asks for errno", source: `// Package native calls C.
package native

// static int check(void *pointer) { return pointer != 0; }
import "C"

import (
	"fmt"
	"unsafe"
)

// Check asks C, and why.
func Check(pointer unsafe.Pointer) (bool, error) {
	answer, failure := C.check(pointer)
	if failure != nil {
		return false, fmt.Errorf("asking: %d", failure.Error())
	}
	return answer == 1, nil
}
`, stand: `func Check(pointer unsafe.Pointer) (Int, error) { asked++; return Int(asked), nil }
type Int int32`,
			finding: "native.go:16:37 cohere-go/printf", isReported: true},
		{name: "a constant handed on under C's own name", source: `// Package native calls C.
package native

// #define SQLITE_OK 0
import "C"

// SQLITE_OK is C's answer for no error.
const SQLITE_OK = C.SQLITE_OK
`, stand: `const SQLITE_OK = 0`,
			finding: "native.go:8:7 cohere-go/consistency-no-screaming-snake-case", isReported: false},
		{name: "a type and a variable handed on", source: `// Package native calls C.
package native

// typedef int My_config;
// static int Stdin_name;
import "C"

// My_config is C's.
type My_config = C.My_config

// Stdin_name is C's.
var Stdin_name = C.Stdin_name
`, stand: `type My_config int32
var Stdin_name int32`,
			finding: "native.go:9:6 cohere-go/consistency-no-screaming-snake-case", isReported: false},
		{name: "names handed on that ours would spell out", source: `// Package native calls C.
package native

// #define MaxURL 3
// #define ErrConfig 4
import "C"

// MaxURL is C's.
const MaxURL = C.MaxURL

// ErrConfig is C's.
const ErrConfig = C.ErrConfig
`, stand: `const MaxURL = 3
const ErrConfig = 4`,
			finding: "native.go:9:7 cohere-go/consistency-no-uppercase-initialism", isReported: false},
		{name: "a constant of C's under another name", source: `// Package native calls C.
package native

// #define SQLITE_OK 0
import "C"

// SQLITE_FINE is ours.
const SQLITE_FINE = C.SQLITE_OK
`, stand: `const SQLITE_OK = 0`,
			finding: "native.go:8:7 cohere-go/consistency-no-screaming-snake-case", isReported: true},
		{name: "a comment below a line that ends in a name of C's", source: `// Package native calls C.
package native

// #define FLOOR 3
import "C"

// IsAbove says whether value is above C's floor.
func IsAbove(value int) bool {
	floor := C.FLOOR
	// The floor itself is not above it.
	if value > floor {
		return true
	}
	return false
}
`, stand: `const FLOOR = 3`,
			finding: "native.go:11:2 cohere-go/S1008", isReported: false},
		{name: "a directive below a field of a type of C's", source: `// Package native calls C.
package native

// #include <stdlib.h>
import "C"

type holder struct {
	first C.int
	//lint:ignore U1000 C's own layout has it.
	second C.int
}

// First is what a holder holds.
func First() int { return int(holder{first: 1}.first) }
`, stand: `type Int int32`,
			finding: "native.go:10:2 cohere-go/U1000", isReported: false},
		{name: "an error of C's with a short name", source: `// Package native calls C.
package native

// static int check(int value) { return value; }
import "C"

// Check asks C why.
func Check() error {
	_, err := C.check(1)
	return err
}
`, stand: `type Int int32
func Check(value Int) (Int, error) { asked++; return value, nil }`,
			finding: "native.go:9:5 cohere-go/consistency-no-abbreviated-identifier", isReported: true},
		{name: "an error of C's with a letter for a name", source: `// Package native calls C.
package native

// static int check(int value) { return value; }
import "C"

// Check asks C why.
func Check() error {
	_, e := C.check(1)
	return e
}
`, stand: `type Int int32
func Check(value Int) (Int, error) { asked++; return value, nil }`,
			finding: "native.go:9:5 cohere-go/consistency-no-ambiguous-identifier", isReported: true},
		{name: "dots the cgo tool never reads", source: `// Package native calls C.
package native

// #include <stdlib.h>
import "C"

import "fmt"

// Free copies data to C and gives it back.
func Free(data []byte) string {
	C.free(C.CBytes(data...))
	return fmt.Sprintf("%s", 1)
}
`, stand: `func Free(pointer unsafe.Pointer) { asked++ }
func CBytes(data ...byte) unsafe.Pointer { asked++; return unsafe.Pointer(&data[0]) }`,
			finding: "native.go:12:22 cohere-go/printf", isReported: true},
	} {
		test.Run(shape.name, func(test *testing.T) {
			test.Parallel()
			startsOfC := map[string]bool{}
			for index, line := range strings.Split(shape.source, "\n") {
				for _, at := range nameOfCsOwn.FindAllStringIndex(line, -1) {
					startsOfC[fmt.Sprintf("%d:%d", index+1, at[0]+1)] = true
				}
				if at := strings.Index(line, `"C"`); at >= 0 {
					startsOfC[fmt.Sprintf("%d:%d", index+1, at+1)] = true
				}
			}
			stand := "// Package c stands in for C.\npackage c\n\nimport \"unsafe\"\n\nvar asked int\n\n" +
				"// Asked is how often it was.\nfunc Asked(unsafe.Pointer) int { return asked }\n\n" +
				shape.stand + "\n"
			callsC := shape.judged(test, shape.source, nil, startsOfC)
			callsGo := shape.judged(test, shape.twin(), map[string]string{"c/c.go": stand}, startsOfC)
			if !slices.Equal(callsC, callsGo) {
				test.Errorf("the file that calls C has\n\t%s\nwhere the one that calls Go has\n\t%s",
					strings.Join(callsC, "\n\t"), strings.Join(callsGo, "\n\t"))
			}
			place, ruleName, _ := strings.Cut(shape.finding, " ")
			isFound := slices.ContainsFunc(callsC, func(each string) bool {
				return strings.HasPrefix(each, place+"-") && strings.Contains(each, " "+ruleName+": ")
			})
			if isFound != shape.isReported {
				test.Errorf("the run found %q, with %s wanted among them: %v", callsC, shape.finding, shape.isReported)
			}
		})
	}
}
