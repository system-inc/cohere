package generated_project

import (
	"fmt"
	"slices"
	"strings"
)

// accessorName is a member some class holds as an accessor and some interface declares, with its type and a value of it.
type accessorName struct {
	name  string
	of    string
	value string
}

// shape is the name of the interface in Shapes.ts that declares the accessor's member and nothing else.
func (accessor accessorName) shape() string {
	return strings.ToUpper(accessor.name[:1]) + accessor.name[1:] + "ShapeInterface"
}

// accessorNames are the accessors the modules' classes hold, and the members their copies' interfaces declare.
var accessorNames = []accessorName{
	{name: "weight", of: "number", value: "this.held * 2"},
	{name: "label", of: "string", value: "`label ${this.held}`"},
	{name: "content", of: "string", value: "`content ${this.held}`"},
	{name: "amount", of: "number", value: "this.held + 1"},
	{name: "signal", of: "string", value: "`signal ${this.held}`"},
	{name: "color", of: "string", value: "`color ${this.held}`"},
}

// imported is the names a file imports, by the path of the file each is from.
type imported map[string][]string

// add imports name from path, once, `type ` before a name that is a type.
func (names imported) add(path string, name string) {
	if !slices.Contains(names[path], name) {
		names[path] = append(names[path], name)
	}
}

// text is the import statements, by path, each with its names sorted by letter, whatever their case.
func (names imported) text() string {
	var paths []string
	for path := range names {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	var written strings.Builder
	for _, path := range paths {
		sorted := slices.SortedFunc(slices.Values(names[path]), func(one string, other string) int {
			return strings.Compare(strings.ToLower(strings.TrimPrefix(one, "type ")),
				strings.ToLower(strings.TrimPrefix(other, "type ")))
		})
		from := path
		if strings.HasPrefix(path, "source/") {
			from = "@project/" + path
		}
		// A statement of types alone says so once, before its names.
		keyword := "import"
		if !slices.ContainsFunc(sorted, func(name string) bool { return !strings.HasPrefix(name, "type ") }) {
			keyword = "import type"
			for index, name := range sorted {
				sorted[index] = strings.TrimPrefix(name, "type ")
			}
		}
		line := fmt.Sprintf("%s { %s } from '%s';\n", keyword, strings.Join(sorted, ", "), from)
		if len(line) > 121 {
			line = fmt.Sprintf("%s {\n    %s,\n} from '%s';\n", keyword, strings.Join(sorted, ",\n    "), from)
		}
		written.WriteString(line)
	}
	return written.String()
}

// The files every module may import from.
const (
	collectionsPath = "source/foundation/Collections"
	shapesPath      = "source/foundation/Shapes"
	gaugePath       = "source/foundation/BaseGauge"
	hubEntryPath    = "source/foundation/HubEntry"
	middlePath      = "source/foundation/Middle"
	leafPath        = "source/foundation/Leaf"
)

// reachRoots is the interface each reach's modules hold a value of, and its file.
var reachRoots = map[reach][2]string{
	reachHub:    {hubEntryPath, "HubEntryInterface"},
	reachMiddle: {middlePath, "MiddleInterface"},
	reachLeaf:   {leafPath, "LeafInterface"},
}

// text is the module's whole file.
func (one *module) text() string {
	names := imported{}
	var body strings.Builder
	write := func(template string, values ...string) {
		body.WriteString("\n" + one.filled(template, values...))
	}
	var members strings.Builder
	if root, held := reachRoots[one.reach]; held {
		names.add(root[0], "type "+root[1])
		members.WriteString("    readonly origin: " + root[1] + ";\n")
	}
	for index, other := range one.imports {
		names.add(other.importPath(), "type "+other.name()+"Interface")
		fmt.Fprintf(&members, "    readonly part%d: %sInterface;\n", index, other.name())
	}
	write(moduleTypes, "MEMBERS", members.String())
	for turn, section := range one.sections {
		each := sectionTexts[section]
		for _, name := range each.imports {
			names.add(collectionsPath, name)
		}
		write(each.text, "TURN", fmt.Sprint(turn))
	}
	if one.class != classNone {
		if one.class == classInheriting {
			names.add(gaugePath, "BaseGauge")
		}
		write(classTexts[one.class], "ACCESSOR", one.accessor.name, "HELD", one.accessor.of, "VALUE", one.accessor.value)
	}
	if one.carries != nil {
		shape := one.carries.accessor.shape()
		names.add(one.carries.importPath(), one.carries.name()+"Gauge")
		names.add(shapesPath, "type "+shape)
		write(roadText, "SHAPE", shape, "CARRIED", one.carries.name()+"Gauge")
	}
	if one.copies {
		write(copyText, "ACCESSOR", one.accessor.name, "HELD", one.accessor.of)
	}
	if one.component {
		write(componentText)
		shown := one
		if one.renders != nil {
			shown = one.renders
			names.add(shown.importPath(), shown.name())
		}
		write(pageText, "SHOWN", shown.name())
	}
	return names.text() + body.String()
}

// filled is template with the module's own names in it, and each of values, a word and what stands for it.
func (one *module) filled(template string, values ...string) string {
	return strings.NewReplacer(append([]string{"NAME", one.name(), "NUMBER", fmt.Sprint(one.number)}, values...)...).
		Replace(template)
}

// moduleTypes is the types every module declares.
const moduleTypes = `export interface NAMEInterface {
    readonly identifier: string;
    readonly measure: number;
    readonly status: 'Open' | 'Closed' | 'Waiting';
    readonly place: { readonly row: number; readonly column: number; readonly region: string };
MEMBERS}

export type NAMEStateType =
    | { readonly kind: 'Waiting'; readonly since: number }
    | { readonly kind: 'Moving'; readonly record: NAMEInterface; readonly speed: number }
    | { readonly kind: 'Settled'; readonly totals: Readonly<Record<string, number>> };
`

// section is one piece of type work, written over the module's own types: its text and what it imports from
// Collections.ts.
type section struct {
	imports []string
	text    string
}

// sectionTexts are the kinds of type work a module holds.
var sectionTexts = []section{
	{imports: []string{"gathered", "mapped"}, text: `export function gatherNAMETurnTURN(
    records: readonly NAMEInterface[],
): ReadonlyMap<NAMEInterface['status'], readonly number[]> {
    const groups = gathered(records, (record) => record.status);
    return mapped(groups, (group) => group.map((record) => record.measure + record.place.row + TURN));
}
`},
	{text: `export function describeNAMETurnTURN(state: NAMEStateType): string {
    switch(state.kind) {
        case 'Waiting':
            return ` + "`waiting since ${state.since + TURN}`" + `;
        case 'Moving':
            return ` + "`${state.record.identifier} at ${state.speed}`" + `;
        case 'Settled':
            return Object.keys(state.totals).join(', ');
    }
}
`},
	{imports: []string{"type SettledType", "settled"}, text: `export async function loadNAMETurnTURN(
    records: readonly NAMEInterface[],
): Promise<readonly SettledType<NAMEInterface>[]> {
    const loaded = await Promise.all(records.map((record) => settled(Promise.resolve(record))));
    return loaded.filter((each) => each.kind === 'Kept' && each.value.measure > TURN);
}
`},
	{imports: []string{"type FlattenedType", "valueAt"}, text: `export type NAMEFlatTurnTURNType = FlattenedType<{ readonly turnTURN: NAMEInterface }>;

export function flatNAMETurnTURN(flat: NAMEFlatTurnTURNType): number {
    return valueAt(flat, 'turnTURN.measure') + valueAt(flat, 'turnTURN.place.row');
}
`},
	{imports: []string{"arranged"}, text: `export function arrangeNAMETurnTURN(record: NAMEInterface): string {
    const arrangement = arranged({
        first: { value: record.identifier, order: TURN, weigh: (value: string) => value.length },
        second: { value: record.place, order: NUMBER, weigh: (value: NAMEInterface['place']) => value.row },
        third: { value: [record.measure, TURN], order: 3, weigh: (value: readonly number[]) => value.length },
    });
    return arrangement.map((each) => ` + "`${each.key} ${each.weight}`" + `).join(' ');
}
`},
	{imports: []string{"type ChangesType", "changed"}, text: `export function changeNAMETurnTURN(record: NAMEInterface, measure: number): NAMEInterface {
    const changes: ChangesType<NAMEInterface> = {
        measure: (value) => value + measure,
        status: (value) => (value === 'Open' ? 'Closed' : 'Waiting'),
        place: (value) => ({ row: value.row + TURN, column: value.column, region: value.region }),
    };
    return changed(record, changes);
}
`},
}

// classTexts is each kind of class, whose accessor a copy loses.
var classTexts = map[classKind]string{
	classPlain: `export class NAMEGauge {
    private readonly held: number;

    constructor(held: number) {
        this.held = held;
    }

    get ACCESSOR(): HELD {
        return VALUE;
    }
}
`,
	classInheriting: `export class NAMEGauge extends BaseGauge {
    readonly steps: number = NUMBER;
}
`,
	classGeneric: `export class NAMEGauge<Value> {
    readonly kept: readonly Value[];
    private readonly held: number;

    constructor(kept: readonly Value[]) {
        this.kept = kept;
        this.held = kept.length;
    }

    get ACCESSOR(): HELD {
        return VALUE;
    }
}
`,
	classTagged: `export class NAMEGauge {
    readonly steps: number = NUMBER;

    get [Symbol.toStringTag](): string {
        return ` + "`gauge of ${this.steps}`" + `;
    }
}
`,
}

// roadText carries another module's class to the interface that declares its accessor's member.
const roadText = `export function carryNAME(held: number): SHAPE {
    return new CARRIED(held);
}
`

// copyText spreads a value of an interface that declares a member some class holds as an accessor. No class is carried
// to the interface, so the copy is never reported, and telling so asks after every class with that accessor.
const copyText = `export interface NAMESampleInterface {
    readonly ACCESSOR: HELD;
    readonly taken: number;
}

export function copyNAME(sample: NAMESampleInterface): NAMESampleInterface {
    return { ...sample, taken: NUMBER };
}
`

// componentText spreads its props, a callback among them, so the copy is plain only while every use renders it.
const componentText = `export interface NAMEProperties {
    readonly title: string;
    readonly onOpen?: () => void;
}

export function NAME(properties: NAMEProperties) {
    return <div {...properties} />;
}
`

// pageText renders the module's own component and another's.
const pageText = `export const shownNAME = (
    <section>
        <NAME title="own" />
        <SHOWN title="other" />
    </section>
);
`
