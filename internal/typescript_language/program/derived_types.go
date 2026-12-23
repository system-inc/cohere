package program

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// derivedTypes is what a derived rule's findings, or the design-system class's, rest on beside their own key: nothing,
// or the types the file sees.
type derivedTypes uint8

const (
	derivedReadsNoTypes derivedTypes = iota
	derivedReadsContents
	derivedReadsShapes
)

// derivedTypesOf is what subject, a derived or a design-system rule, rests on: the shapes of the files its file imports
// when it claims TypeReachShapes, and their contents when it reads types and claims nothing.
func derivedTypesOf(subject rule.Entry) derivedTypes {
	switch {
	case !subject.NeedsTypeChecker && subject.ProgramReads&rule.ReadsModuleResolution == 0:
		return derivedReadsNoTypes
	case subject.TypeReach == rule.TypeReachShapes:
		return derivedReadsShapes
	}
	return derivedReadsContents
}

// derivedTypesOfClass is what rules that replay together rest on: contents when any of them does, so one that claims
// nothing holds the rest to its key, else shapes when any reads types.
func derivedTypesOfClass(subjects []rule.Entry) derivedTypes {
	class := derivedReadsNoTypes
	for _, subject := range subjects {
		switch derivedTypesOf(subject) {
		case derivedReadsContents:
			return derivedReadsContents
		case derivedReadsShapes:
			class = derivedReadsShapes
		}
	}
	return class
}

// typesHold is whether what the rules see of their file's types is what entry was recorded under.
func (types derivedTypes) typesHold(entry LintCacheEntry, keys cacheKeys) bool {
	switch types {
	case derivedReadsContents:
		return entry.TypeFingerprint == keys.typeFingerprint
	case derivedReadsShapes:
		return entry.ShapeFingerprint == keys.shapeFingerprint
	}
	return true
}
