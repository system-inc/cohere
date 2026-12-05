// Records what `import assert from 'node:assert/strict'` reads against its namespace, for the strict assert
// fix of nexus/import-require-node-namespace. Run by hand, never by a test, and commit what it prints:
//
//   node internal/typescript_language/rules/nexus/testdata/import_require_node_namespace/strict_assert_probe.mjs \
//     > internal/typescript_language/rules/nexus/testdata/import_require_node_namespace/strict_assert_probe.json
import strictDefault from 'node:assert/strict';
import * as namespace from 'node:assert/strict';

const members = {};
for (const name of Object.keys(namespace).filter((key) => key !== 'default').sort()) {
    members[name] = { identical: strictDefault[name] === namespace[name] };
}

process.stdout.write(JSON.stringify({
    node: process.version,
    command: 'node internal/typescript_language/rules/nexus/testdata/import_require_node_namespace/strict_assert_probe.mjs',
    defaultIsNamespaceOk: strictDefault === namespace.ok,
    members,
}, null, 4) + '\n');
