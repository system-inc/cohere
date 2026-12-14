// An arrow forwarding to the library's Array.isArray, whose claim no program body proves.
const values: readonly (readonly string[] | string)[] = [['a'], 'b'];
const lists = values.filter((value) => Array.isArray(value));
console.log(String(lists.length));
