package nexus

// contractMarkerFiles declare the contract markers the way a library does, beside the files the rows import them
// through: Markers.ts as Nexus declares them, Reexport.ts passing them on with `export *`, NotIdentity.ts declaring
// each name in a shape that is no marker, and Wrapper.ts wrapping each in a generic alias of its own. Each row's
// subject imports what it reads from one of them.
var contractMarkerFiles = map[string]string{
	"/repository/source/Markers.ts": `export type MutatedType<Value> = Value;
export type ProcessStateType<Value> = Value;
export type InstallsAccessorType<Value> = Value;
export type RunsInOrderType<Value> = Value;
`,
	"/repository/source/Reexport.ts": `export * from './Markers';
`,
	// A body that isn't the type parameter changes the type it marks, so the name alone counts for nothing. A write
	// through `any` is declined on its own, so MutatedType's and ProcessStateType's keep the parameter's type and
	// add to it, which leaves the write visible.
	"/repository/source/NotIdentity.ts": `export type MutatedType<Value> = Value & { readonly marked?: true };
export type ProcessStateType<Value> = Value & { readonly marked?: true };
export type InstallsAccessorType<Value> = any;
export type RunsInOrderType<Value> = any;
`,
	// The identity in all but a constraint or a default, which no marker carries.
	"/repository/source/Constrained.ts": `export type MutatedType<Value extends object> = Value;
`,
	"/repository/source/Defaulted.ts": `export type MutatedType<Value = number[]> = Value;
`,
	"/repository/source/Wrapper.ts": `import type { MutatedType, ProcessStateType, InstallsAccessorType, RunsInOrderType } from './Markers';
export type LocalMutatedType<Value> = MutatedType<Value>;
export type LocalProcessStateType<Value> = ProcessStateType<Value>;
export type LocalInstallsAccessorType<Value> = InstallsAccessorType<Value>;
export type LocalRunsInOrderType<Value> = RunsInOrderType<Value>;
`,
}

// contractMarkerProgram is the marker files with each of files added, the subject among them.
func contractMarkerProgram(files map[string]string) map[string]string {
	program := map[string]string{}
	for name, source := range contractMarkerFiles {
		program[name] = source
	}
	for name, source := range files {
		program[name] = source
	}
	return program
}
