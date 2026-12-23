package adamic

import "slices"

/*
 * joinCopyParts is the index of the files parts were read from, the same whether each was read just now or kept from an
 * earlier run, since it asks no checker and no file. The parts may come in any order: the classes are put in their
 * files' order here, and a query asks only what is reached, which no order of the roads changes.
 */
func joinCopyParts(parts []copyPart) *flowAdmissions {
	admissions := &flowAdmissions{
		classes:        map[string][]accessorClass{},
		named:          map[string]accessorClass{},
		roads:          map[flowKey][]flowKey{},
		instantiations: map[string][]flowKey{},
		seeds:          map[string][]flowKey{},
		handed:         map[flowPackage][]flowKey{},
		closures:       map[flowPackage]packageClosure{},
		reached:        map[string]*flowReached{},
	}
	var classes []copyClass
	// The files write the same few roads over and over, so each is taken once.
	joined := map[copyRoad]bool{}
	for _, part := range parts {
		classes = append(classes, part.classes...)
		for _, road := range part.roads {
			if joined[road] {
				continue
			}
			joined[road] = true
			if _, named := admissions.roads[road.from]; !named && road.from.generic() {
				admissions.instantiations[road.from.declaration] = append(
					admissions.instantiations[road.from.declaration], road.from)
			}
			admissions.roads[road.from] = append(admissions.roads[road.from], road.to)
		}
		for _, seed := range part.seeds {
			admissions.seeds[seed.class] = append(admissions.seeds[seed.class], seed.to)
		}
		admissions.narrowedFromAnything = append(admissions.narrowedFromAnything, part.narrowedFromAnything...)
		for _, handed := range part.handed {
			if !slices.Contains(admissions.handed[handed.from], handed.key) {
				admissions.handed[handed.from] = append(admissions.handed[handed.from], handed.key)
			}
		}
	}
	sortByPath(classes)
	for _, class := range classes {
		held := accessorClass{name: class.name, file: class.file}
		admissions.named[class.name] = held
		for _, accessor := range class.accessors {
			admissions.classes[accessor] = append(admissions.classes[accessor], held)
		}
	}
	return admissions
}
