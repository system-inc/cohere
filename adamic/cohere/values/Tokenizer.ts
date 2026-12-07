/*
 * A port of cohere's internal/format/css/values/tokenize.go to Adamic 0.1: postcss-values-parser
 * 2.0.1, lib/tokenize.js. Each piece names the Go it reads as.
 *
 * The Go walks UTF-16 code units held in a []uint16, as upstream's charCodeAt and slice do. The port's
 * strings are UTF-16 already, so it walks them as upstream does, and the Go's stand-ins for JavaScript
 * go back to being JavaScript:
 *
 *   - The Go's undefinedNext (math.MinInt, with an endColumnIsNaN flag) is upstream's `next` before
 *     anything assigns it. Here `next` starts as NaN, which is what `undefined - offset` is, so a
 *     bracket or paren token's end column comes out NaN, or stale, as upstream's does.
 *   - The Go's charCodeAt returns -1 past either end, standing in for NaN; here it is NaN.
 *   - A throw is a Result, since 0.1 has no exceptions. Its message is upstream's String(error).
 *   - indexOf from a position is written with slice, since stage 0 doesn't lower indexOf's second
 *     argument yet (gap 1 in `Gaps.md`).
 */

// The token kinds are upstream's token[0].
export type TokenKindType =
    | 'space'
    | 'colon'
    | 'comma'
    | '{'
    | '}'
    | '('
    | ')'
    | 'string'
    | 'atword'
    | 'word'
    | 'operator'
    | 'comment'
    | '#'
    | 'unicoderange';

// tokenize.go: token, upstream's token array: [type, value, startLine, startColumn, endLine, endColumn,
// index]. endColumn may be NaN.
export interface TokenInterface {
    readonly kind: TokenKindType;
    readonly value: string;
    readonly startLine: number;
    readonly startColumn: number;
    readonly endLine: number;
    readonly endColumn: number;
    readonly index: number;
}

// What tokenize gives: the tokens, or the TokenizeError's String(error).
export type TokenizedType =
    { readonly kind: 'Ok'; readonly tokens: TokenInterface[] } | { readonly kind: 'Error'; readonly message: string };

const singleQuote = 0x27; // '
const backslash = 0x5c; // \
const slash = 0x2f; // /
const period = 0x2e; // .
const asterisk = 0x2a; // *
const minus = 0x2d; // -
const plus = 0x2b; // +
const pound = 0x23; // #
const newline = 0x0a;
const space = 0x20;
const feed = 0x0c;
const tab = 0x09;
const cr = 0x0d;
const lowerE = 0x65; // e
const upperE = 0x45; // E
const digit0 = 0x30;
const digit9 = 0x39;
const lowerU = 0x75; // u
const upperU = 0x55; // U

// tokenize.go: atEnd, upstream's /[ \n\t\r\{\(\)'"\\;,/]/g at one index.
function atEnd(css: string, index: number): boolean {
    switch(css.charCodeAt(index)) {
        case 0x20:
        case 0x0a:
        case 0x09:
        case 0x0d:
        case 0x7b:
        case 0x28:
        case 0x29:
        case 0x27:
        case 0x22:
        case 0x5c:
        case 0x3b:
        case 0x2c:
        case 0x2f:
            return true;
    }
    return false;
}

// tokenize.go: wordEnd, upstream's /[ \n\t\r\(\)\{\}\*:;@!&'"\+\|~>,\[\]\\]|\/(?=\*)/g at one index.
function wordEnd(css: string, index: number): boolean {
    switch(css.charCodeAt(index)) {
        case 0x20:
        case 0x0a:
        case 0x09:
        case 0x0d:
        case 0x28:
        case 0x29:
        case 0x7b:
        case 0x7d:
        case 0x2a:
        case 0x3a:
        case 0x3b:
        case 0x40:
        case 0x21:
        case 0x26:
        case 0x27:
        case 0x22:
        case 0x2b:
        case 0x7c:
        case 0x7e:
        case 0x3e:
        case 0x2c:
        case 0x5b:
        case 0x5d:
        case 0x5c:
            return true;
        case 0x2f:
            return css.charCodeAt(index + 1) === asterisk;
    }
    return false;
}

// tokenize.go: wordEndNum, upstream's /[ \n\t\r\(\)\{\}\*:;@!&'"\-\+\|~>,\[\]\\]|\//g at one index.
function wordEndNumber(css: string, index: number): boolean {
    switch(css.charCodeAt(index)) {
        case 0x20:
        case 0x0a:
        case 0x09:
        case 0x0d:
        case 0x28:
        case 0x29:
        case 0x7b:
        case 0x7d:
        case 0x2a:
        case 0x3a:
        case 0x3b:
        case 0x40:
        case 0x21:
        case 0x26:
        case 0x27:
        case 0x22:
        case 0x2d:
        case 0x2b:
        case 0x7c:
        case 0x7e:
        case 0x3e:
        case 0x2c:
        case 0x5b:
        case 0x5d:
        case 0x5c:
        case 0x2f:
            return true;
    }
    return false;
}

// tokenize.go: alphaNum, upstream's /^[a-z0-9]/i. JavaScript's case-insensitive class without the u
// flag folds only within ASCII here, so this is a plain ASCII test. NaN is none of them.
export function isAlphanumeric(code: number): boolean {
    return (code >= 0x61 && code <= 0x7a) || (code >= 0x41 && code <= 0x5a) || (code >= 0x30 && code <= 0x39);
}

// tokenize.go: unicodeRange, upstream's /^[a-f0-9?\-]/i.
function unicodeRange(code: number): boolean {
    return (
        (code >= 0x61 && code <= 0x66) ||
        (code >= 0x41 && code <= 0x46) ||
        (code >= 0x30 && code <= 0x39) ||
        code === 0x3f ||
        code === minus
    );
}

// tokenize.go: regexLastIndex, `regex.lastIndex = from; regex.test(css); regex.lastIndex` for the
// one-character global regexes above: one past the match, or 0 when there is none. The regex is a
// function, as the Go passes it.
function regexLastIndex(css: string, from: number, matches: (css: string, index: number) => boolean): number {
    for(let index = from; index < css.length; index++) {
        if(matches(css, index)) {
            return index + 1;
        }
    }
    return 0;
}

// tokenize.go: indexOfUnits, css.indexOf(search, from), for a search that isn't empty. Written with
// slice, since stage 0 doesn't lower indexOf's second argument yet (gap 1 in `Gaps.md`).
function indexOfFrom(css: string, search: string, from: number): number {
    const start = Math.max(from, 0);
    const found = css.slice(start).indexOf(search);
    return found === -1 ? -1 : found + start;
}

// tokenize.go: tokenize.
export function tokenize(input: string, loose: boolean): TokenizedType {
    const tokens: TokenInterface[] = [];
    const css = input;
    let offset = -1;
    let line = 1;
    let position = 0;
    let parentCount = 0;
    let isURLArgument = false;

    let code: number;
    // upstream's `next` is undefined until assigned, and undefined - offset is NaN.
    let next = NaN;
    let quote: string;
    let escaped: boolean;
    let escapePosition: number;

    const push = function(
        kind: TokenKindType,
        value: string,
        startLine: number,
        startColumn: number,
        endLine: number,
        endColumn: number,
        index: number,
    ): void {
        tokens.push({ kind, value, startLine, startColumn, endLine, endColumn, index });
    };

    const unclosed = (what: string): TokenizedType => ({
        kind: 'Error',
        message: `TokenizeError: Unclosed ${what} at line: ${line}, column: ${position - offset}, token: ${position}`,
    });

    while(position < css.length) {
        code = css.charCodeAt(position);

        if(code === newline) {
            offset = position;
            line += 1;
        }

        // Each case is written as its code, with the constant's name beside it: stage 0 doesn't lower a case
        // that names a constant yet (gap 3 in `Gaps.md`).
        switch(code) {
            case 0x0a: // newline
            case 0x20: // space
            case 0x09: // tab
            case 0x0d: // cr
            case 0x0c: // feed
                next = position;
                do {
                    next += 1;
                    code = css.charCodeAt(next);
                    if(code === newline) {
                        offset = next;
                        line += 1;
                    }
                } while(code === space || code === newline || code === tab || code === cr || code === feed);

                push('space', css.slice(position, next), line, position - offset, line, next - offset, position);

                position = next - 1;
                break;

            case 0x3a: // colon
                next = position + 1;
                push('colon', css.slice(position, next), line, position - offset, line, next - offset, position);

                position = next - 1;
                break;

            case 0x2c: // comma
                next = position + 1;
                push('comma', css.slice(position, next), line, position - offset, line, next - offset, position);

                position = next - 1;
                break;

            case 0x7b: // openBracket
                push('{', '{', line, position - offset, line, next - offset, position);
                break;

            case 0x7d: // closeBracket
                push('}', '}', line, position - offset, line, next - offset, position);
                break;

            case 0x28: {
                // openParen
                parentCount++;
                const previous = tokens.at(-1);
                isURLArgument =
                    !isURLArgument &&
                    parentCount === 1 &&
                    previous !== undefined &&
                    previous.kind === 'word' &&
                    previous.value === 'url';
                push('(', '(', line, position - offset, line, next - offset, position);
                break;
            }

            case 0x29: // closeParen
                parentCount--;
                isURLArgument &&= parentCount > 0;
                push(')', ')', line, position - offset, line, next - offset, position);
                break;

            case 0x27: // singleQuote
            case 0x22: // doubleQuote
                quote = code === singleQuote ? "'" : '"';
                next = position;
                do {
                    escaped = false;
                    next = indexOfFrom(css, quote, next + 1);
                    if(next === -1) {
                        return unclosed('quote');
                    }
                    escapePosition = next;
                    while(css.charCodeAt(escapePosition - 1) === backslash) {
                        escapePosition -= 1;
                        escaped = !escaped;
                    }
                } while(escaped);

                push('string', css.slice(position, next + 1), line, position - offset, line, next - offset, position);
                position = next;
                break;

            case 0x40: {
                // at
                const lastIndex = regexLastIndex(css, position + 1, atEnd);

                if(lastIndex === 0) {
                    next = css.length - 1;
                }
                else {
                    next = lastIndex - 2;
                }

                push('atword', css.slice(position, next + 1), line, position - offset, line, next - offset, position);
                position = next;
                break;
            }

            case 0x5c: // backslash
                next = position;

                // Upstream reads the next character into code here and then tests an `escape` variable that
                // nothing assigns, so the backslash is always a one-character word, the branch that would take
                // the escaped character is dead, and nothing reads that code before the loop reads the next.

                push('word', css.slice(position, next + 1), line, position - offset, line, next - offset, position);

                position = next;
                break;

            case 0x2b: // plus
            case 0x2d: // minus
            case 0x2a: {
                // asterisk
                next = position + 1;
                const nextCharacter = css.charCodeAt(position + 1);

                // Upstream also computes a prevChar here that it never reads.

                // if the operator is immediately followed by a word character, then we
                // have a prefix of some kind, and should fall-through. eg. -webkit

                // look for --* for custom variables
                if(code === minus && nextCharacter === minus) {
                    next++;

                    push('word', css.slice(position, next), line, position - offset, line, next - offset, position);

                    position = next - 1;
                    break;
                }

                push('operator', css.slice(position, next), line, position - offset, line, next - offset, position);

                position = next - 1;
                break;
            }

            default:
                if(
                    code === slash &&
                    (css.charCodeAt(position + 1) === asterisk ||
                        (loose && !isURLArgument && css.charCodeAt(position + 1) === slash))
                ) {
                    const isStandardComment = css.charCodeAt(position + 1) === asterisk;

                    if(isStandardComment) {
                        next = indexOfFrom(css, '*/', position + 2) + 1;
                        if(next === 0) {
                            return unclosed('comment');
                        }
                    }
                    else {
                        const newlinePosition = indexOfFrom(css, '\n', position + 2);

                        if(newlinePosition !== -1) {
                            next = newlinePosition - 1;
                        }
                        else {
                            next = css.length;
                        }
                    }

                    const content = css.slice(position, next + 1);
                    const lines = content.split('\n');
                    const last = lines.length - 1;

                    const nextLine = last > 0 ? line + last : line;
                    const nextOffset = last > 0 ? next - (lines[last] ?? '').length : offset;

                    push('comment', content, line, position - offset, nextLine, next - nextOffset, position);

                    offset = nextOffset;
                    line = nextLine;
                    position = next;
                }
                else if(code === pound && !isAlphanumeric(css.charCodeAt(position + 1))) {
                    next = position + 1;

                    push('#', css.slice(position, next), line, position - offset, line, next - offset, position);

                    position = next - 1;
                }
                else if((code === lowerU || code === upperU) && css.charCodeAt(position + 1) === plus) {
                    next = position + 2;

                    do {
                        next += 1;
                        code = css.charCodeAt(next);
                    } while(next < css.length && unicodeRange(code));

                    push(
                        'unicoderange',
                        css.slice(position, next),
                        line,
                        position - offset,
                        line,
                        next - offset,
                        position,
                    );
                    position = next - 1;
                }
                else if(code === slash) {
                    // catch a regular slash, that isn't a comment
                    next = position + 1;

                    push('operator', css.slice(position, next), line, position - offset, line, next - offset, position);

                    position = next - 1;
                }
                else {
                    let regex = wordEnd;
                    let isWordEndNumber = false;

                    // we're dealing with a word that starts with a number
                    // those get treated differently
                    if(code >= digit0 && code <= digit9) {
                        regex = wordEndNumber;
                        isWordEndNumber = true;
                    }

                    const lastIndex = regexLastIndex(css, position + 1, regex);

                    if(lastIndex === 0) {
                        next = css.length - 1;
                    }
                    else {
                        next = lastIndex - 2;
                    }

                    // Exponential number notation with minus or plus: 1e-10, 1e+10
                    if(isWordEndNumber || code === period) {
                        const ncode = css.charCodeAt(next);
                        const ncode1 = css.charCodeAt(next + 1);
                        const ncode2 = css.charCodeAt(next + 2);

                        if(
                            (ncode === lowerE || ncode === upperE) &&
                            (ncode1 === minus || ncode1 === plus) &&
                            ncode2 >= digit0 &&
                            ncode2 <= digit9
                        ) {
                            const exponentLastIndex = regexLastIndex(css, next + 2, wordEndNumber);

                            if(exponentLastIndex === 0) {
                                next = css.length - 1;
                            }
                            else {
                                next = exponentLastIndex - 2;
                            }
                        }
                    }

                    push('word', css.slice(position, next + 1), line, position - offset, line, next - offset, position);
                    position = next;
                }
                break;
        }

        position++;
    }

    return { kind: 'Ok', tokens };
}
