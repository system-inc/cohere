// Package reexported is ours, and declares the names reexports hands on. A re-export spells the name it hands on, so
// each is judged here, where it is declared, once.
package reexported

type JSONValue struct{} // want `"JSONValue" .* Use "JsonValue"`

const MaxID = 3 // want `"MaxID" .* Use "MaxId"`

var HomeURL = "home" // want `"HomeURL" .* Use "HomeUrl"`

const ZoneID, OffsetID = 4, 5 // want `"ZoneID" .* Use "ZoneId"` `"OffsetID" .* Use "OffsetId"`

// Names spelled as words, which reexports hands on under another spelling.
type JsonDocument struct{}

const MinId = 1

var BaseUrl = "base"

// Names reexports reads through a conversion and a call.
const ParseID = 2 // want `"ParseID" .* Use "ParseId"`

var CacheURL = "cache" // want `"CacheURL" .* Use "CacheUrl"`

// Identity hands back what it is given, a call that computes a value of its own.
func Identity(value string) string { return value }

// A function, which reexports hands on as a variable, and one spelled as words, which it hands on under another
// spelling.
func ParseURL() {} // want `"ParseURL" .* Use "ParseUrl"`

func LoadUrl() {}

// Generic types, which reexports hands on through an alias passing its parameters straight through, and through
// aliases that swap, fix or drop an argument.
type BoxURL[Item any] struct{ item Item } // want `"BoxURL" .* Use "BoxUrl"`

type PairID[Key comparable, Value comparable] struct { // want `"PairID" .* Use "PairId"`
	key   Key
	value Value
}

type SwappedID[Key comparable, Value comparable] struct { // want `"SwappedID" .* Use "SwappedId"`
	key   Key
	value Value
}

type FixedURL[Item any] struct{ item Item } // want `"FixedURL" .* Use "FixedUrl"`

type PartialID[Key comparable, Value comparable] struct { // want `"PartialID" .* Use "PartialId"`
	key   Key
	value Value
}
