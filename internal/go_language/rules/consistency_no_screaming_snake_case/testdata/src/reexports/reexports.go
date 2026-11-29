// Package reexports hands on names other packages declare. A re-export of another package's object under that
// object's own name spells a name chosen where the object is declared, so it is judged there: reexported's in its
// own run, and the standard library's and the stand-in for golang.org/x/sys's never, since they are upstream's.
package reexports

import (
	"os"
	"unicode"

	"golang.org/x/sys/unix"

	"reexported"
)

type HTTP_CLIENT = reexported.HTTP_CLIENT

const MAX_RETRIES = reexported.MAX_RETRIES

var DEFAULT_HOST = reexported.DEFAULT_HOST

// os is no system package, so only the re-export leaves these.
const O_RDONLY = os.O_RDONLY

var Old_Italic = unicode.Old_Italic

type Stat_t = unix.Stat_t

// Each name of a spec is judged against its own value: the first names another, and the second re-exports its own.
const OTHER_PORT, MAX_PORT = reexported.MIN_PORT, reexported.MAX_PORT // want "`OTHER_PORT` is in screaming snake case"

// Under another spelling than the object's, the name is ours.
type HTTP_SERVER = reexported.HttpServer // want "`HTTP_SERVER` is in screaming snake case; spell it `HttpServer`"

const MAX_COUNT = reexported.MaxCount // want "`MAX_COUNT` is in screaming snake case; spell it `MaxCount`"

var BASE_URL = reexported.BaseUrl // want "`BASE_URL` is in screaming snake case; spell it `BaseUrl`"

// A conversion or a call computes a value of its own, which the name here names. reexported is no system package, so
// the conversion mirrors no system constant either.
const RETRY_LIMIT = int(reexported.RETRY_LIMIT) // want "`RETRY_LIMIT` is in screaming snake case; spell it `RetryLimit`"

var CACHE_HOST = reexported.Identity(reexported.CACHE_HOST) // want "`CACHE_HOST` is in screaming snake case"

// A name declared inside a function is local to it and re-exports nothing.
func local() int {
	const MAX_RETRIES = reexported.MAX_RETRIES // want "`MAX_RETRIES` is in screaming snake case; spell it `maxRetries`"
	return MAX_RETRIES
}

// A variable hands on a function as a value, re-exporting it under its own name, and under another spelling is ours.
var Parse_line = reexported.Parse_line

var Load_line = reexported.LoadLine // want "`Load_line` has an underscore in it; spell it `LoadLine`"

// A generic alias that passes its own parameters straight through re-exports the generic type.
type Box_list[Item any] = reexported.Box_list[Item]

type Pair_map[Key comparable, Value comparable] = reexported.Pair_map[Key, Value]

// Swapped, fixed or partly fixed arguments make a type of the alias's own.
type Swapped_map[Key comparable, Value comparable] = reexported.Swapped_map[Value, Key] // want "`Swapped_map` has an underscore in it"

type Fixed_list[Item any] = reexported.Fixed_list[int] // want "`Fixed_list` has an underscore in it; spell it `FixedList`"

type Partial_map[Key comparable] = reexported.Partial_map[Key, int] // want "`Partial_map` has an underscore in it"
