// Dependencies - Third-party
import { panic, programArguments, readTextFile } from 'adamic';

// Dependencies - Local Components
import { formatFile } from './FileFormatter.ts';
import { escaped, unescaped } from './Transport.ts';
const commandArguments = programArguments();
const batch = commandArguments[0] === '--cases';
const input = readTextFile(
    commandArguments[batch ? 1 : 0] ?? panic('usage: statementsMain.ts <statement-file> | --cases <batch> [width]'),
);
if(input.kind === 'Error') panic(input.message);
const settings = {
    printWidth: commandArguments[2] === undefined ? 120 : Number(commandArguments[2]),
    tabWidth: 4,
    useTabs: false,
};
if(batch) {
    for(const line of input.text.split('\n')) {
        if(line === '') continue;
        const result = formatFile(unescaped(line.slice(1)), settings);
        console.log(result.kind === 'Ok' ? `ok\t${escaped(result.text)}` : `notyet\t${result.reason}`);
    }
}
else {
    const result = formatFile(input.text, settings);
    if(result.kind === 'NotYet') panic(`printer slice not yet: ${result.reason}`);
    if(result.text !== '') console.log(result.text.slice(0, -1));
}
