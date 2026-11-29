// Package reexports hands on names other packages declare. A re-export of another package's object under that
// object's own name spells a name chosen where the object is declared, so it is judged there: reexported's in its
// own run, and the standard library's never, since it is upstream's.
package reexports

import (
	"encoding/base64"
	"net/url"
	"unicode/utf8"

	"reexported"
)

type JSONValue = reexported.JSONValue

const MaxID = reexported.MaxID

var HomeURL = reexported.HomeURL

type URL = url.URL

const UTFMax = utf8.UTFMax

var RawURLEncoding = base64.RawURLEncoding

// Each name of a spec is judged against its own value: the first names another, and the second re-exports its own.
const OtherID, OffsetID = reexported.ZoneID, reexported.OffsetID // want `"OtherID" .* Use "OtherId"`

// Under another spelling than the object's, the name is ours.
type JSONDocument = reexported.JsonDocument // want `"JSONDocument" .* Use "JsonDocument"`

const MinID = reexported.MinId // want `"MinID" .* Use "MinId"`

var BaseURL = reexported.BaseUrl // want `"BaseURL" .* Use "BaseUrl"`

// A conversion or a call computes a value of its own, which the name here names.
const ParseID = int(reexported.ParseID) // want `"ParseID" .* Use "ParseId"`

var CacheURL = reexported.Identity(reexported.CacheURL) // want `"CacheURL" .* Use "CacheUrl"`

// A name declared inside a function is local to it and re-exports nothing.
func local() int {
	const MaxID = reexported.MaxID // want `"MaxID" .* Use "MaxId"`
	return MaxID
}

// A variable hands on a function as a value, re-exporting it under its own name, and under another spelling is ours.
var ParseURL = reexported.ParseURL

var LoadURL = reexported.LoadUrl // want `"LoadURL" .* Use "LoadUrl"`

// A generic alias that passes its own parameters straight through re-exports the generic type.
type BoxURL[Item any] = reexported.BoxURL[Item]

type PairID[Key comparable, Value comparable] = reexported.PairID[Key, Value]

// Swapped, fixed or partly fixed arguments make a type of the alias's own.
type SwappedID[Key comparable, Value comparable] = reexported.SwappedID[Value, Key] // want `"SwappedID" .* Use "SwappedId"`

type FixedURL[Item any] = reexported.FixedURL[int] // want `"FixedURL" .* Use "FixedUrl"`

type PartialID[Key comparable] = reexported.PartialID[Key, int] // want `"PartialID" .* Use "PartialId"`
