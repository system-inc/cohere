package adamic

// flowStructure is what an object type no declaration names is written as, and whether each part of it is settled.
type flowStructure struct {
	text    string
	settled bool
}

// add writes one more part of the structure, by its name or, where that isn't settled, as `_`.
func (structure *flowStructure) add(parts []string, before string, name string, settled bool, after string) []string {
	if !settled {
		structure.settled = false
		return append(parts, before+"_"+after)
	}
	return append(parts, before+name+after)
}
