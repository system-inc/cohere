package program

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// derivedTypes is what a derived rule's findings rest on beside its key: nothing, or the types its file sees.
type derivedTypes uint8

const (
	derivedReadsNoTypes derivedTypes = iota
	derivedReadsContents
	derivedReadsShapes
)

// derivedTypesOf is what subject, a derived rule, rests on: the shapes of the files its file imports when it claims
// TypeReachShapes, and their contents when it reads types and claims nothing.
func derivedTypesOf(subject rule.Entry) derivedTypes {
	switch {
	case !subject.NeedsTypeChecker && subject.ProgramReads&rule.ReadsModuleResolution == 0:
		return derivedReadsNoTypes
	case subject.TypeReach == rule.TypeReachShapes:
		return derivedReadsShapes
	}
	return derivedReadsContents
}

// typesHold is whether what the rule sees of its file's types is what entry was recorded under.
func (types derivedTypes) typesHold(entry LintCacheEntry, keys cacheKeys) bool {
	switch types {
	case derivedReadsContents:
		return entry.TypeFingerprint == keys.typeFingerprint
	case derivedReadsShapes:
		return entry.ShapeFingerprint == keys.shapeFingerprint
	}
	return true
}
