// The abstract method claims nothing of its own. The override claims `value is string`, and its body hands the
// test to a boolean function, which proves nothing.
abstract class Column {
    abstract isDialect(value: unknown): value is string;
}
function looksLikeDialect(value: unknown): boolean {
    return typeof value === 'string' && value !== '';
}
class TextColumn extends Column {
    isDialect(value: unknown): value is string {
        return looksLikeDialect(value);
    }
}
const column: Column = new TextColumn();
console.log(String(column.isDialect('pg')) + ' ' + String(column.isDialect('')));
