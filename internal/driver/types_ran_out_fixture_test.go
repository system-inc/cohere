package driver

// deepType is a type that nests as deep as it is told, twenty or so at the most, past which the checker gives up on it
// at once.
//
// What a test of types that run out costs is how it has the checker give up, once for each checker that asks, and
// again under the race detector at about seven times the price. The intersection has it stop a hundred types deep, as
// TS5114. Without it the type ends in a tail call, which the checker follows a thousand times over a tuple that grows
// by one each time, before it says TS2589: a run on twelve checkers of a project with six such types cost 35 times as
// much (#fxdsexm). A type wrapped in a property is the same tail call, since the checker reads through it, and one
// wrapped in a tuple costs more still.
const deepType = "export type Deep<Size extends number, Held extends unknown[] = []> =\n" +
	"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]> & { deep: Size };\n"
