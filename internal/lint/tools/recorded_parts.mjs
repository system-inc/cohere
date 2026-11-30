/*
 * Write a generated set of lines as plain JSON parts under 50 KB, the shape internal/testing/recorded's
 * Parts reads: files named a prefix, a number from 1 and .json, each saying which part it is of how many
 * (#1mcvp3r). cohere is public, and its gate refuses a file under testdata over 51,200 bytes, so a
 * generator whose output can outgrow that writes it here rather than as one file.
 *
 * Each part is opening, its run of lines joined by a comma and a newline, and closing, with opening and
 * closing given the part's number and the count: the generator says what a part's JSON around its lines
 * is, and this module only says where the lines are cut. A line is never cut in two, so a line longer
 * than a part is refused rather than written over the limit.
 */

import { existsSync, mkdirSync, readdirSync, unlinkSync, writeFileSync } from 'node:fs';
import * as NodePath from 'node:path';

// The most bytes one part holds, recorded.PartLimit on the Go side
export const partLimit = 50_000;

// The most bytes a file under testdata may hold, which the landing gate refuses past: a set that fits
// stays one file
export const fileLimit = 51_200;

// partTexts cuts lines into parts of at most partLimit bytes, each framed by frame(part, parts)
export function partTexts(lines, frame) {
    // The frame is measured at the widest numbering any set reaches, so the estimate is never under the
    // bytes a part is written in
    const widest = frame(99_999, 99_999);
    const overhead = Buffer.byteLength(widest.opening) + Buffer.byteLength(widest.closing);
    const runs = [];
    let run = [];
    let size = overhead;
    for(const line of lines) {
        const cost = Buffer.byteLength(line) + 2;
        if(overhead + cost > partLimit) {
            throw new Error(`a line of ${cost} bytes is too long for a part of ${partLimit}: ${line.slice(0, 200)}`);
        }
        if(run.length > 0 && size + cost > partLimit) {
            runs.push(run);
            run = [];
            size = overhead;
        }
        run.push(line);
        size += cost;
    }
    if(run.length > 0) runs.push(run);
    return runs.map(function(partLines, index) {
        const { opening, closing } = frame(index + 1, runs.length);
        return opening + partLines.join(',\n') + closing;
    });
}

// writeParts writes texts into directory as <prefix>1.json and on, and removes each part a longer set
// left there past them, so the directory holds what Parts reads and nothing older
export function writeParts(directory, prefix, texts) {
    mkdirSync(directory, { recursive: true });
    texts.forEach((text, index) => writeFileSync(NodePath.join(directory, `${prefix}${index + 1}.json`), text));
    removePartsPast(directory, prefix, texts.length);
}

// removePartsPast removes directory's parts named prefix numbered past count
export function removePartsPast(directory, prefix, count) {
    if(!existsSync(directory)) return;
    const partName = new RegExp(`^${prefix.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}([1-9][0-9]*)\\.json$`, 'u');
    for(const name of readdirSync(directory)) {
        const match = name.match(partName);
        if(match && Number(match[1]) > count) unlinkSync(NodePath.join(directory, name));
    }
}
