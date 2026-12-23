package generated_project

import "strings"

// accessorName is a member some class holds as an accessor and some interface declares, with its type and a value.
type accessorName struct {
	name  string
	of    string
	value string
}

// accessorNames are the accessors the modules' classes hold, and the members their copies' interfaces declare. Each has
// its interface in Shapes.ts (accessorName.shape).
var accessorNames = []accessorName{
	{name: "weight", of: "number", value: "this.held * 2"},
	{name: "label", of: "string", value: "`label ${this.held}`"},
	{name: "content", of: "string", value: "`content ${this.held}`"},
	{name: "amount", of: "number", value: "this.held + 1"},
	{name: "signal", of: "string", value: "`signal ${this.held}`"},
	{name: "color", of: "string", value: "`color ${this.held}`"},
}

// shape is the name of the interface in Shapes.ts that declares the accessor's member and nothing else.
func (accessor accessorName) shape() string {
	return strings.ToUpper(accessor.name[:1]) + accessor.name[1:] + "ShapeInterface"
}
