package program

// ComponentFingerprints is the graph's own, over its Shapes, made once and safe to ask from any worker. Asked only once
// Shapes is set. The callers only read it.
func (graph *Graph) ComponentFingerprints() ComponentFingerprints {
	graph.OwnShapeFingerprints()
	return graph.shapeComponents
}
