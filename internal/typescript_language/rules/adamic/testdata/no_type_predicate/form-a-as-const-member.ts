// Form (a): an inferred claim from `===` against a member of an `as const` object literal bound to a `const`.
const PoolKeys = { table: 'pools/table.json', jobs: 'jobs/one.json' } as const;
const keys: readonly string[] = ['pools/table.json', 'jobs/one.json'];
const pools = keys.filter((key) => key === PoolKeys.table);
console.log(pools.join(' '));
