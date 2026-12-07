import { Parser } from '../../../../typescript/parser/Parser.ts';
const parser = new Parser('type X = {');
console.log(`${parser.file()}`);
