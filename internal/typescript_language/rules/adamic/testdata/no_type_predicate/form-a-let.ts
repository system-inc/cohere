// Form (a) refuses a `let`, even one whose type is one literal.
let poolTableKey: 'pools/table.json' = 'pools/table.json';
const keys: readonly string[] = ['pools/table.json', 'jobs/one.json'];
const pools = keys.filter((key) => key === poolTableKey);
console.log(pools.join(' '));
