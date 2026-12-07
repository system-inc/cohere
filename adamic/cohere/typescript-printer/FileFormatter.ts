// Complete files over supported statement shapes; unsupported syntax fails loudly.
// Dependencies - Types
import type { SettingsOptions } from './Documents.ts';

// Dependencies - Local Components
import { formatProgram, read, type ResultType } from './Expressions.ts';
import { hasBlankLine } from './Syntax.ts';
export function formatFile(source: string, settings: SettingsOptions): ResultType {
    if(source.startsWith('#!') || source.startsWith('\ufeff#!') || source.includes('/*') || source.includes('//'))
        return { kind: 'NotYet', reason: 'comment-attachment' };
    if(hasBlankLine(source) || source.includes('\r')) return { kind: 'NotYet', reason: 'source-trivia' };
    const reading = read(source, 'statements.ts', (parser) => parser.file());
    return formatProgram(reading.parser, reading.root, source, settings);
}
