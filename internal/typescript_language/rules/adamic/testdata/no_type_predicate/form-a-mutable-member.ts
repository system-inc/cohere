// Form (a) refuses a mutable property, even one whose type is one literal.
const poolKeys: { table: 'pools/table.json' } = { table: 'pools/table.json' };
const keys: readonly string[] = ['pools/table.json', 'jobs/one.json'];
const pools = keys.filter((key) => key === poolKeys.table);
console.log(pools.join(' '));
