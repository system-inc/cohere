interface Node { kind: number }
interface Identifier extends Node { kind: 80; readonly escapedText: string }
function guard(node: Node): node is Identifier { const alias = node; const yes = node.kind === 80; alias.kind = 11; return yes; }
console.log(String(guard({ kind: 80 })));
