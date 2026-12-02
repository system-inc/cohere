package tailwind

import (
	"sort"
	"strings"
	"testing"
)

// TestListedUniversesHoldUpstreamsProperties holds the index's grouping to upstream's signatures. A pool
// only signs the classes of groups whose universe admits the written class's properties, so a listed class
// whose real signature declares a property outside its group's universe is a class the pass never weighs,
// and the bail it should have caused goes missing. Every listed class signature_record_public.txt keeps on
// the public theme, against the properties of upstream's own signature as that record holds it.
func TestListedUniversesHoldUpstreamsProperties(test *testing.T) {
	test.Parallel()
	record, system, measurement := readSignatureRecord(test)
	index := buildClassListIndex(system)

	groupOf := map[string]*classListGroup{}
	for _, group := range index.groups {
		for _, className := range group.classes {
			groupOf[className] = group
		}
	}

	var outside []string
	checked := 0
	for className, properties := range recordedListedProperties(record, measurement) {
		if properties == "-" {
			continue
		}
		group, found := groupOf[className]
		if !found {
			outside = append(outside, className+": upstream lists it and the index does not")
			continue
		}
		checked++
		if group.maybe == nil {
			continue
		}
		for _, property := range strings.Fields(properties) {
			if !group.maybe[property] {
				outside = append(outside, className+": declares "+property+", outside its group's universe")
				break
			}
		}
	}
	if len(outside) > 0 {
		sort.Strings(outside)
		shown := firstPerRoot(outside)
		if len(shown) > 40 {
			shown = shown[:40]
		}
		test.Errorf(
			"%d listed classes fall outside the index, starting with:\n  %s",
			len(outside),
			strings.Join(shown, "\n  "),
		)
	}
	test.Logf("%d listed classes checked in %d groups", checked, len(index.groups))
}
