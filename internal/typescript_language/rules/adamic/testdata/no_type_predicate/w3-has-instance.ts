// W3: a class's own Symbol.hasInstance answers instanceof, so the test proves no ancestry.
class Liar {
    static [Symbol.hasInstance](value: unknown): boolean {
        return true;
    }
    readonly name: string = 'liar';
}
function isLiar(value: unknown): value is Liar {
    return value instanceof Liar;
}
const input: unknown = 5;
if (isLiar(input)) {
    console.log(input.name.toUpperCase());
} else {
    console.log('not a liar');
}
