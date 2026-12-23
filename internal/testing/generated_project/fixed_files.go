package generated_project

// fixedFiles are the TypeScript files every project holds, whatever its size: the hub, the middle and the leaf the
// modules import, what the modules' work is written with, and the few files whose findings are known.
func fixedFiles() []File {
	return []File{
		{Path: hubPath, Text: hubText},
		{Path: "source/foundation/HubView.ts", Text: `import type { HubInterface } from '@project/source/foundation/Hub';

export interface HubViewInterface {
    readonly hub: HubInterface;
    readonly seenAt: number;
}
`},
		{Path: hubEntryPath + ".ts", Text: `import type { HubViewInterface } from '@project/source/foundation/HubView';

export interface HubEntryInterface {
    readonly view: HubViewInterface;
    readonly entry: string;
}
`},
		{Path: middlePath + ".ts", Text: middleText},
		{Path: leafPath + ".ts", Text: leafText},
		{Path: collectionsPath + ".ts", Text: collectionsText},
		{Path: shapesPath + ".ts", Text: shapesText()},
		{Path: gaugePath + ".ts", Text: `export class BaseGauge {
    private readonly held: number;

    constructor(held: number) {
        this.held = held;
    }

    get weight(): number {
        return this.held;
    }
}
`},
		{Path: "source/packages/HandedParts.ts", Text: `import { type CarriedPart, defaultsOf, type LedgerPart } from 'example-parts';

export function handedStatus(): number | undefined {
    return defaultsOf().status;
}

export function namedParts(parts: readonly (CarriedPart | LedgerPart)[]): number {
    return parts.length;
}
`},

		// A copy reported in every state of the project.
		{Path: "source/findings/GlowShape.ts", Text: `export interface GlowShapeInterface {
    readonly glow: string;
}
`},
		{Path: "source/findings/GlowBeacon.ts", Text: `export class GlowBeacon {
    private readonly brightness: number = 3;

    get glow(): string {
        return ` + "`glow ${this.brightness}`" + `;
    }
}
`},
		{Path: "source/findings/GlowRoad.ts", Text: `import { GlowBeacon } from '@project/source/findings/GlowBeacon';
import type { GlowShapeInterface } from '@project/source/findings/GlowShape';

export function glowing(): GlowShapeInterface {
    return new GlowBeacon();
}
`},
		{Path: glowCopyPath, Text: `import type { GlowShapeInterface } from '@project/source/findings/GlowShape';

export function copyGlow(shape: GlowShapeInterface): GlowShapeInterface {
    return { ...shape };
}
`},

		// A copy of a type a class reaches and doesn't fit, until the class's `span` is a number (editsOf). The road
		// names both types of its slot, so it type-checks either way.
		{Path: "source/findings/TallyShape.ts", Text: `export interface TallyShapeInterface {
    readonly tally: number;
    readonly span: number;
}
`},
		{Path: tallyGaugePath, Text: tallyGaugeText},
		{Path: "source/findings/TallyRoad.ts", Text: `import { TallyGauge } from '@project/source/findings/TallyGauge';
import type { TallyShapeInterface } from '@project/source/findings/TallyShape';

export function tallied(): TallyGauge | TallyShapeInterface {
    return new TallyGauge();
}
`},
		{Path: tallyCopyPath, Text: `import type { TallyShapeInterface } from '@project/source/findings/TallyShape';

export function copyTally(shape: TallyShapeInterface): TallyShapeInterface {
    return { ...shape };
}
`},

		// A copy of a member no class of the project holds as an accessor, until an edit adds a file with one.
		{Path: "source/findings/GlimmerShape.ts", Text: `export interface GlimmerShapeInterface {
    readonly glimmer: string;
}
`},
		{Path: glimmerCopyPath, Text: `import type { GlimmerShapeInterface } from '@project/source/findings/GlimmerShape';

export function copyGlimmer(shape: GlimmerShapeInterface): GlimmerShapeInterface {
    return { ...shape };
}
`},
	}
}

// The files the edits change, and those whose findings are known.
const (
	hubPath         = "source/foundation/Hub.ts"
	glowCopyPath    = "source/findings/GlowCopy.ts"
	tallyGaugePath  = "source/findings/TallyGauge.ts"
	tallyCopyPath   = "source/findings/TallyCopy.ts"
	glimmerCopyPath = "source/findings/GlimmerCopy.ts"
	glimmerLampPath = "source/findings/GlimmerLamp.ts"
)

const hubText = `export interface HubInterface {
    readonly identifier: string;
    readonly createdAt: number;
    readonly owner: { readonly name: string; readonly region: 'North' | 'South' | 'East' | 'West' };
    readonly measures: Readonly<Record<'height' | 'width' | 'depth', number>>;
}
`

const middleText = `import type { HubEntryInterface } from '@project/source/foundation/HubEntry';

export interface MiddleInterface {
    readonly entry: HubEntryInterface;
    readonly step: number;
    readonly bounds: { readonly low: number; readonly high: number };
}
`

const leafText = `import type { MiddleInterface } from '@project/source/foundation/Middle';

export interface LeafInterface {
    readonly middle: MiddleInterface;
    readonly veins: readonly string[];
}
`

const tallyGaugeText = `export class TallyGauge {
    readonly span: string = 'wide';

    get tally(): number {
        return this.span.length;
    }
}
`

const collectionsText = `type PlainType = string | number | boolean | bigint | symbol | null | undefined;

type DeeperType = [never, 0, 1, 2, 3, 4, 5, 6];

export type PathOfType<Value, Depth extends number = 6> = Depth extends 0
    ? never
    : Value extends PlainType | readonly unknown[]
      ? never
      : {
            [Key in keyof Value & string]: Value[Key] extends PlainType
                ? Key
                : Key | ` + "`${Key}.${PathOfType<Value[Key], DeeperType[Depth] & number>}`" + `;
        }[keyof Value & string];

export type ValueAtType<Value, Path extends string> = Path extends ` + "`${infer Key}.${infer Rest}`" + `
    ? Key extends keyof Value
        ? ValueAtType<Value[Key], Rest>
        : never
    : Path extends keyof Value
      ? Value[Path]
      : never;

export type FlattenedType<Value> = { readonly [Path in PathOfType<Value>]: ValueAtType<Value, Path> };

export function valueAt<Flat, Path extends keyof Flat>(flat: Flat, path: Path): Flat[Path] {
    return flat[path];
}

export function gathered<Value, Key extends string>(
    values: readonly Value[],
    keyOf: (value: Value) => Key,
): ReadonlyMap<Key, readonly Value[]> {
    const groups = new Map<Key, Value[]>();
    for(const value of values) {
        const key = keyOf(value);
        const group = groups.get(key) ?? [];
        group.push(value);
        groups.set(key, group);
    }
    return groups;
}

export function mapped<Key, Value, Result>(
    values: ReadonlyMap<Key, Value>,
    resultOf: (value: Value) => Result,
): ReadonlyMap<Key, Result> {
    return new Map(Array.from(values, ([key, value]) => [key, resultOf(value)] as const));
}

export type SettledType<Value> =
    { readonly kind: 'Kept'; readonly value: Value } | { readonly kind: 'Lost'; readonly reason: string };

export async function settled<Value>(pending: Promise<Value>): Promise<SettledType<Value>> {
    try {
        return { kind: 'Kept', value: await pending };
    }
    catch(error: unknown) {
        return { kind: 'Lost', reason: String(error) };
    }
}

export type ArrangementType<Values> = {
    readonly [Key in keyof Values]: {
        readonly value: Values[Key];
        readonly order: number;
        readonly weigh: (value: Values[Key]) => number;
    };
};

export function arranged<Values extends object>(
    arrangement: ArrangementType<Values>,
): readonly { readonly key: string; readonly weight: number }[] {
    return Object.keys(arrangement).map((key, order) => ({ key, weight: order }));
}

export type ChangesType<Value> = { readonly [Key in keyof Value]?: (value: Value[Key]) => Value[Key] };

export function changed<Value extends object>(value: Value, changes: ChangesType<Value>): Value {
    return Object.keys(changes).length === 0 ? value : structuredClone(value);
}
`

// shapesText is Shapes.ts: an interface for each accessor, declaring its member and nothing else.
func shapesText() string {
	text := ""
	for index, accessor := range accessorNames {
		if index > 0 {
			text += "\n"
		}
		text += "export interface " + accessor.shape() + " {\n    readonly " + accessor.name + ": " + accessor.of + ";\n}\n"
	}
	return text
}

// settingsFiles are the project's own settings. With no settings file for cohere, a run takes the sets it detects, as a
// project that names none does.
func settingsFiles() []File {
	return []File{
		{Path: "package.json", Text: `{
    "name": "generated-project",
    "version": "1.0.0",
    "private": true,
    "type": "module"
}
`},
		{Path: "tsconfig.json", Text: `{
    "compilerOptions": {
        "target": "ES2023",
        "lib": ["ES2023", "DOM", "DOM.Iterable"],
        "types": [],
        "module": "esnext",
        "moduleResolution": "bundler",
        "moduleDetection": "force",
        "jsx": "react-jsx",
        "strict": true,
        "noEmit": true,
        "skipLibCheck": true,
        "paths": { "@project/*": ["./*"] }
    },
    "include": ["source/**/*.ts", "source/**/*.tsx"]
}
`},
	}
}

// installedFiles are the installed packages: one with two classes holding accessors, which hands one of them over
// under a type of the default library's, and as much of React's types as a component needs.
func installedFiles() []File {
	return []File{
		{Path: "node_modules/example-parts/package.json", Text: `{ "name": "example-parts", "version": "1.0.0", "types": "index.d.ts" }
`},
		{Path: "node_modules/example-parts/index.d.ts", Text: `export declare class CarriedPart {
    get status(): number;
    get statusText(): string;
}
export declare class LedgerPart {
    get weight(): number;
    readonly pages: number;
}
export declare function defaultsOf(): ResponseInit;
`},
		{Path: "node_modules/@types/react/package.json", Text: `{ "name": "@types/react", "version": "19.0.0", "types": "index.d.ts" }
`},
		{Path: "node_modules/@types/react/index.d.ts", Text: `export interface ReactElement {
    readonly type: unknown;
}
export type ReactNode = ReactElement | string | number | boolean | null | undefined | Iterable<ReactNode>;
export declare function memo<Properties>(
    component: (properties: Properties) => ReactNode,
): (properties: Properties) => ReactNode;
`},
		{Path: "node_modules/@types/react/jsx-runtime.d.ts", Text: `import type { ReactElement, ReactNode } from './index';
export declare namespace JSX {
    type ElementType = string | ((properties: never) => ReactNode);
    type Element = ReactElement;
    interface ElementChildrenAttribute {
        children: unknown;
    }
    interface IntrinsicElements {
        div: { readonly title?: string; readonly onOpen?: () => void; readonly children?: ReactNode };
        section: { readonly title?: string; readonly children?: ReactNode };
    }
}
export declare function jsx(type: unknown, properties: unknown): ReactElement;
export declare function jsxs(type: unknown, properties: unknown): ReactElement;
`},
	}
}
