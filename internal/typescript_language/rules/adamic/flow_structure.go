package adamic

// flowStructure is what an object type no declaration names is written as, and whether each part of it is settled.
type flowStructure struct {
	text    string
	settled bool
}

// add writes one more part of the structure.
func (structure *flowStructure) add(parts []string, before string, name string, settled bool, after string) []string {
	written := name
	if !settled {
		written, structure.settled = "_", false
	}
	return append(parts, before+written+after)
}
