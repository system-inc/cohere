package tailwind

import "sync"

// canonicalizerShared is what every feature set's Canonicalizer over one design system has in common.
type canonicalizerShared struct {
	system     *LoadedDesignSystem
	byFeatures sync.Map
	// classIndex is the index, built once per design system, on the first ask. A build that panics panics for every
	// asker, so each rule that needs the index is named as crashed and none reads a missing one.
	classIndex func() *classListIndex
}

// newCanonicalizerShared is what the canonicalizers over system share, with nothing built.
func newCanonicalizerShared(system *LoadedDesignSystem) *canonicalizerShared {
	return &canonicalizerShared{
		system:     system,
		classIndex: sync.OnceValue(func() *classListIndex { return buildClassListIndex(system) }),
	}
}
