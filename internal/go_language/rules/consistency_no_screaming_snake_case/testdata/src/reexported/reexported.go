// Package reexported is ours, and declares the names reexports hands on. A re-export spells the name it hands on, so
// each is judged here, where it is declared, once.
package reexported

type HTTP_CLIENT struct{} // want "`HTTP_CLIENT` is in screaming snake case; spell it `HttpClient`"

const MAX_RETRIES = 3 // want "`MAX_RETRIES` is in screaming snake case; spell it `MaxRetries`"

var DEFAULT_HOST = "localhost" // want "`DEFAULT_HOST` is in screaming snake case; spell it `DefaultHost`"

const MIN_PORT, MAX_PORT = 1, 2 // want "`MIN_PORT` is in screaming snake case" "`MAX_PORT` is in screaming snake case"

// Names in MixedCaps, which reexports hands on under another spelling.
type HttpServer struct{}

const MaxCount = 4

var BaseUrl = "base"

// Names reexports reads through a conversion and a call.
const RETRY_LIMIT = 5 // want "`RETRY_LIMIT` is in screaming snake case; spell it `RetryLimit`"

var CACHE_HOST = "cache" // want "`CACHE_HOST` is in screaming snake case; spell it `CacheHost`"

// Identity hands back what it is given, a call that computes a value of its own.
func Identity(value string) string { return value }
