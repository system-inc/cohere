// Form (a): an inferred claim from `===` against a `const` binding of one literal type.
const poolTableKey = 'pools/table.json';
const keys: readonly string[] = ['pools/table.json', 'jobs/one.json'];
const pools = keys.filter((key) => key === poolTableKey);
console.log(pools.join(' '));
