package imports

import (
	"strings"
)

// PlatformHeading, ThirdPartyHeading and LocalHeading are the headings every program has, whatever its aliases.
const (
	PlatformHeading   = "Platform"
	ThirdPartyHeading = "Third-party"
	LocalHeading      = "Local"
)

// OrganizedGroupOrder is the sequence of headings structure/consistency-require-organized-imports renders, farthest
// origin to nearest: what the code runs on, every other package, then the house's own layers from the bottom up, then
// the file's neighbours. A file is organized when its imports appear under these headings in this order.
//
// The order is Kirk's (#76rs2g8): a reader writing an import knows its heading from the line being typed, with
// nothing to count or classify. Base and Structure share the fourth place, since a tree is built on one or the other,
// and each is rendered only when the program declares its alias. A program's other aliases get headings of their own
// between Project and Local, which HouseAliases.Headings places.
var OrganizedGroupOrder = []string{
	PlatformHeading,
	ThirdPartyHeading,
	"Nexus",
	"Base",
	"Structure",
	"Nexus Project",
	"Project",
	LocalHeading,
}

// organizedGroupHeaderPrefix opens the line comment above every group in the organized rendering.
const organizedGroupHeaderPrefix = "// Dependencies - "

// OrganizedGroupHeader is the line comment that opens one group in the organized rendering.
func OrganizedGroupHeader(group string) string {
	return organizedGroupHeaderPrefix + group
}

// nodeBuiltinModules are the bare specifiers that name a Node built-in without the `node:` prefix.
var nodeBuiltinModules = map[string]bool{
	"assert": true, "async_hooks": true, "buffer": true, "child_process": true, "cluster": true,
	"console": true, "constants": true, "crypto": true, "dgram": true, "diagnostics_channel": true,
	"dns": true, "domain": true, "events": true, "fs": true, "http": true, "http2": true,
	"https": true, "inspector": true, "module": true, "net": true, "os": true, "path": true,
	"perf_hooks": true, "process": true, "punycode": true, "querystring": true, "readline": true,
	"repl": true, "stream": true, "string_decoder": true, "sys": true, "timers": true, "tls": true,
	"trace_events": true, "tty": true, "url": true, "util": true, "v8": true, "vm": true,
	"wasi": true, "worker_threads": true, "zlib": true,
}

// platformPackages are the packages the code runs on, each with its subpaths: `react/jsx-runtime` and `next/server`
// are the same platform as `react` and `next`, and `@cloudflare/workers-types/experimental` the same types.
var platformPackages = []string{"react", "react-dom", "next", "@cloudflare/workers-types"}

// IsPlatformImportSource reports an import of what the code runs on, a closed list: `node:` and the bare Node
// built-ins, `cloudflare:`, `@cloudflare/workers-types`, and React, React DOM and Next with their subpaths. Every
// other package is Third-party, `@cloudflare/containers` and `next-intl` among them.
func IsPlatformImportSource(source string) bool {
	if strings.HasPrefix(source, "node:") || strings.HasPrefix(source, "cloudflare:") {
		return true
	}
	firstSegment, _, _ := strings.Cut(source, "/")
	if nodeBuiltinModules[firstSegment] {
		return true
	}
	for _, packageName := range platformPackages {
		if source == packageName || strings.HasPrefix(source, packageName+"/") {
			return true
		}
	}
	return false
}

// CompareCaseFolded compares two names with case folded, and breaks a tie by bytes, which puts uppercase first, so the
// order is total. It is the order nexus/consistency-require-sorted-named-imports sorts named imports by, and the
// organized rendering writes merged names in it so the two rules agree on one list.
func CompareCaseFolded(first string, second string) int {
	if folded := strings.Compare(strings.ToLower(first), strings.ToLower(second)); folded != 0 {
		return folded
	}
	return strings.Compare(first, second)
}

// CompareModulePaths is the order of statements under one heading: by module path with case folded, and byte order
// breaking a tie, the order nexus/consistency-require-sorted-named-imports gives the names inside the braces, so
// `@nexus/source/Zebra` sorts after `@nexus/source/apple` as `Zebra` sorts after `apple` in a list of names. The
// organized rendering sorts a heading by it, and a fix that adds an import places it by it, so the two agree.
//
// The order inside a heading waits on Kirk's ruling (D5 on #76rs2g8). Byte order, the other candidate, is
// strings.Compare here and nothing else.
func CompareModulePaths(first string, second string) int {
	return CompareCaseFolded(first, second)
}
