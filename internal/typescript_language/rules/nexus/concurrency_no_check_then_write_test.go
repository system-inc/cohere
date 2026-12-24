package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const concurrencyNoCheckThenWriteFile = "source/Subject.ts"

// concurrencyNoCheckThenWriteNodeTypes models `@types/node` 26 as installed in ahra on 2026-10-02:
// the file system and `path` declared under `node:` module names, with `fs.promises` re-exported
// from the promise module.
const concurrencyNoCheckThenWriteNodeTypes = `
declare module 'node:fs' {
    export function existsSync(path: string): boolean;
    export function accessSync(path: string, mode?: number): void;
    export function statSync(path: string, options?: { throwIfNoEntry?: boolean }): { size: number } | undefined;
    export function writeFileSync(path: string, data: string | Uint8Array, options?: string | { flag?: string; encoding?: string }): void;
    export function copyFileSync(source: string, destination: string, mode?: number): void;
    export function renameSync(oldPath: string, newPath: string): void;
    export function createWriteStream(path: string, options?: string | { flags?: string }): { end(): void };
    export function mkdirSync(path: string, options?: { recursive?: boolean }): void;
    export const constants: { COPYFILE_EXCL: number };
    export * as promises from 'node:fs/promises';
}
declare module 'node:fs/promises' {
    export function access(path: string, mode?: number): Promise<void>;
    export function stat(path: string): Promise<{ size: number }>;
    export function writeFile(path: string, data: string | Uint8Array, options?: string | { flag?: string }): Promise<void>;
    export function copyFile(source: string, destination: string, mode?: number): Promise<void>;
    export function rename(oldPath: string, newPath: string): Promise<void>;
    export function mkdir(path: string, options?: { recursive?: boolean }): Promise<number>;
}
declare module 'node:path' {
    namespace path {
        function join(...paths: string[]): string;
        function resolve(...paths: string[]): string;
    }
    export = path;
}
`

// concurrencyNoCheckThenWriteOlderNodeTypes models `@types/node` 20, which declares the API under `fs`
// and re-exports it as `node:fs`, the other way round from 26.
const concurrencyNoCheckThenWriteOlderNodeTypes = `
declare module 'fs' {
    export function existsSync(path: string): boolean;
    export function writeFileSync(path: string, data: string | Uint8Array): void;
}
declare module 'node:fs' {
    export * from 'fs';
}
declare module 'path' {
    namespace path {
        interface PlatformPath {
            join(...paths: string[]): string;
        }
    }
    const path: path.PlatformPath;
    export = path;
}
declare module 'node:path' {
    import path = require('path');
    export = path;
}
`

// concurrencyNoCheckThenWriteSharpPackage models sharp 0.35's ESM declarations as installed in ahra.
var concurrencyNoCheckThenWriteSharpPackage = map[string]string{
	"node_modules/sharp/package.json": `{"name": "sharp", "version": "0.35.3", "types": "index.d.ts"}`,
	"node_modules/sharp/index.d.ts": `
export interface Sharp {
    webp(options?: { quality?: number }): Sharp;
    toFile(fileOut: string): Promise<{ size: number }>;
}
declare function sharp(input?: string): Sharp;
export default sharp;
`,
}

func concurrencyNoCheckThenWriteSource(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func concurrencyNoCheckThenWriteRun(test *testing.T, nodeTypes string, sourceText string) rule_testing.Result {
	test.Helper()
	files := map[string]string{
		"types/node.d.ts":               nodeTypes,
		concurrencyNoCheckThenWriteFile: sourceText,
	}
	for name, contents := range concurrencyNoCheckThenWriteSharpPackage {
		files[name] = contents
	}
	return rule_testing.RunTypedFiles(test, ConcurrencyNoCheckThenWrite, files, concurrencyNoCheckThenWriteFile)
}

// concurrencyNoCheckThenWriteExpect asserts the findings point at exactly these checks, in order,
// with the message naming the write.
func concurrencyNoCheckThenWriteExpect(
	test *testing.T,
	result rule_testing.Result,
	sourceText string,
	wantSpans []string,
	wantWrite string,
) {
	test.Helper()
	wantIds := make([]string, 0, len(wantSpans))
	for range wantSpans {
		wantIds = append(wantIds, concurrencyNoCheckThenWriteId)
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
	for index, diagnostic := range result.Diagnostics {
		reported := sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
		if reported != wantSpans[index] {
			test.Fatalf("finding %d points at\n%s\nwant\n%s", index, reported, wantSpans[index])
		}
		if diagnostic.Message.Description != concurrencyNoCheckThenWriteMessage(wantWrite).Description {
			test.Fatalf("message is %q, want the one naming `%s`", diagnostic.Message.Description, wantWrite)
		}
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
	}
}

// concurrencyNoCheckThenWriteBookCover saves a book's cover under the next free number: an `access`
// loop whose candidate path is a `const` in the loop body, then a plain `writeFile`. Fixed, the write
// claims the name with `flag: 'wx'` and is retried on `EEXIST`. The directory and the extension are read
// into `const`s first, since the rule declines a path read through a property (see
// TestConcurrencyNoCheckThenWriteMissesPropertyReads).
func concurrencyNoCheckThenWriteBookCover(fixed bool) string {
	header := []string{
		"import * as NodeFileSystemPromises from 'node:fs/promises';",
		"import * as NodePath from 'node:path';",
		"interface CoverInput { shelfDirectory: string; image: Uint8Array; extension: string }",
		"export async function saveCover(input: CoverInput): Promise<string> {",
		"    await NodeFileSystemPromises.mkdir(input.shelfDirectory, { recursive: true });",
		"    const shelfDirectory = input.shelfDirectory;",
		"    const extension = input.extension;",
	}
	if !fixed {
		return concurrencyNoCheckThenWriteSource(append(header,
			"    let coverNumber = 0;",
			"    while(true) {",
			"        const candidate = NodePath.join(shelfDirectory, `${coverNumber}.${extension}`);",
			"        try {",
			"            await NodeFileSystemPromises.access(candidate);",
			"            coverNumber++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    const coverPath = NodePath.join(shelfDirectory, `${coverNumber}.${extension}`);",
			"    await NodeFileSystemPromises.writeFile(coverPath, input.image);",
			"    return coverPath;",
			"}",
		)...)
	}
	return concurrencyNoCheckThenWriteSource(append(header,
		"    let coverNumber = 0;",
		"    let coverPath: string | undefined;",
		"    while(coverPath === undefined) {",
		"        const candidatePath = NodePath.join(shelfDirectory, `${coverNumber}.${extension}`);",
		"        try {",
		"            await NodeFileSystemPromises.writeFile(candidatePath, input.image, { flag: 'wx' });",
		"            coverPath = candidatePath;",
		"        }",
		"        catch(error) {",
		"            if((error as { code?: string }).code !== 'EEXIST') {",
		"                throw error;",
		"            }",
		"            coverNumber++;",
		"        }",
		"    }",
		"    return coverPath;",
		"}",
	)...)
}

// concurrencyNoCheckThenWriteLectureVideo saves a lecture's recording: the `access` loop, then a whole
// network download, then the plain `writeFile`, so the write stands five statements after the loop.
// Fixed, the download moves before a loop that claims the name.
func concurrencyNoCheckThenWriteLectureVideo(fixed bool) string {
	header := []string{
		"import * as NodeFileSystemPromises from 'node:fs/promises';",
		"import * as NodePath from 'node:path';",
		"declare function download(url: string): Promise<{ ok: boolean; arrayBuffer(): Promise<ArrayBuffer> }>;",
		"export async function saveLecture(lectureDirectory: string, recordingUrl: string): Promise<string> {",
		"    await NodeFileSystemPromises.mkdir(lectureDirectory, { recursive: true });",
		"    let part = 0;",
	}
	if !fixed {
		return concurrencyNoCheckThenWriteSource(append(header,
			"    while(true) {",
			"        try {",
			"            await NodeFileSystemPromises.access(NodePath.join(lectureDirectory, `${part}.mp4`));",
			"            part++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    const recordingPath = NodePath.join(lectureDirectory, `${part}.mp4`);",
			"    const response = await download(recordingUrl);",
			"    if(!response.ok) {",
			"        throw new Error('The recording did not download');",
			"    }",
			"    const recording = new Uint8Array(await response.arrayBuffer());",
			"    await NodeFileSystemPromises.writeFile(recordingPath, recording);",
			"    return recordingPath;",
			"}",
		)...)
	}
	return concurrencyNoCheckThenWriteSource(append(header,
		"    const response = await download(recordingUrl);",
		"    if(!response.ok) {",
		"        throw new Error('The recording did not download');",
		"    }",
		"    const recording = new Uint8Array(await response.arrayBuffer());",
		"    let recordingPath: string | undefined;",
		"    while(recordingPath === undefined) {",
		"        const candidatePath = NodePath.join(lectureDirectory, `${part}.mp4`);",
		"        try {",
		"            await NodeFileSystemPromises.writeFile(candidatePath, recording, { flag: 'wx' });",
		"            recordingPath = candidatePath;",
		"        }",
		"        catch(error) {",
		"            if((error as { code?: string }).code !== 'EEXIST') {",
		"                throw error;",
		"            }",
		"            part++;",
		"        }",
		"    }",
		"    return recordingPath;",
		"}",
	)...)
}

// concurrencyNoCheckThenWritePageScans is the same loop inside a `urls.map(async ...)` callback that
// downloads every page at once, so the race is between siblings of one call and the loop belongs to a
// nested function.
const concurrencyNoCheckThenWritePageScans = `import * as NodeFileSystemPromises from 'node:fs/promises';
import * as NodePath from 'node:path';
declare function download(url: string): Promise<{ ok: boolean; arrayBuffer(): Promise<ArrayBuffer> }>;
export async function saveScans(urls: string[], bookDirectory: string): Promise<string[]> {
    await NodeFileSystemPromises.mkdir(bookDirectory, { recursive: true });
    const scanPaths: string[] = [];
    const downloads = urls.map(async (url, position) => {
        let page = position;
        while(true) {
            try {
                await NodeFileSystemPromises.access(NodePath.join(bookDirectory, ` + "`${page}.png`" + `));
                page++;
            }
            catch {
                break;
            }
        }

        const scanPath = NodePath.join(bookDirectory, ` + "`${page}.png`" + `);
        const response = await download(url);
        if(!response.ok) throw new Error('The page did not download');

        const scan = new Uint8Array(await response.arrayBuffer());
        await NodeFileSystemPromises.writeFile(scanPath, scan);
        scanPaths.push(scanPath);
    });
    await Promise.all(downloads);
    return scanPaths;
}
`

// concurrencyNoCheckThenWriteReceipt is the loop, counting from a number it is handed, then `copyFile`
// from a temporary file.
const concurrencyNoCheckThenWriteReceipt = `import * as NodeFileSystemPromises from 'node:fs/promises';
import * as NodePath from 'node:path';
export async function keep(orderDirectory: string, first: number, temporaryPath: string): Promise<string> {
    let receiptNumber = first;
    while(true) {
        try {
            await NodeFileSystemPromises.access(NodePath.join(orderDirectory, ` + "`${receiptNumber}.pdf`" + `));
            receiptNumber++;
        }
        catch {
            break;
        }
    }
    const receiptPath = NodePath.join(orderDirectory, ` + "`${receiptNumber}.pdf`" + `);
    await NodeFileSystemPromises.copyFile(temporaryPath, receiptPath);
    const { size: byteSize } = await NodeFileSystemPromises.stat(receiptPath);
    return receiptPath + byteSize;
}
`

// concurrencyNoCheckThenWriteForecastRevision saves a weather station's next revision of a forecast: the
// synchronous `do ... while(existsSync(...))`, whose path reads a `let` the loop builds from its counter,
// then `writeFileSync`. A plain `existsSync` guard stands before the loop. Fixed, the loop claims the name
// with `flag: 'wx'`.
func concurrencyNoCheckThenWriteForecastRevision(fixed bool) string {
	header := []string{
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"export function saveRevision(dayDirectory: string, forecastName: string, report: Uint8Array): string {",
		"    const readingsPath = NodePath.join(dayDirectory, forecastName.replace('.txt', '.csv'));",
		"    if(!NodeFileSystem.existsSync(readingsPath)) {",
		"        return '';",
		"    }",
		"",
		"    const station = forecastName.replace('.txt', '');",
		"    let revision = 1;",
		"    let revisionName: string;",
	}
	if !fixed {
		return concurrencyNoCheckThenWriteSource(append(header,
			"    do {",
			"        revisionName = `${station}-r${revision.toString().padStart(2, '0')}.txt`;",
			"        revision++;",
			"    } while(NodeFileSystem.existsSync(NodePath.join(dayDirectory, revisionName)));",
			"",
			"    const revisionPath = NodePath.join(dayDirectory, revisionName);",
			"    NodeFileSystem.writeFileSync(revisionPath, report);",
			"    return revisionName;",
			"}",
		)...)
	}
	return concurrencyNoCheckThenWriteSource(append(header,
		"    while(true) {",
		"        revisionName = `${station}-r${revision.toString().padStart(2, '0')}.txt`;",
		"        try {",
		"            NodeFileSystem.writeFileSync(NodePath.join(dayDirectory, revisionName), report, { flag: 'wx' });",
		"            break;",
		"        }",
		"        catch(error) {",
		"            if((error as { code?: string }).code !== 'EEXIST') {",
		"                throw error;",
		"            }",
		"            revision++;",
		"        }",
		"    }",
		"    return revisionName;",
		"}",
	)...)
}

// concurrencyNoCheckThenWriteLoanSlip files a loan slip: the same loop, then `copyFileSync`. Fixed, the
// copy refuses an existing file with `COPYFILE_EXCL`.
func concurrencyNoCheckThenWriteLoanSlip(fixed bool) string {
	copy := "    NodeFileSystem.copyFileSync(sourcePath, slipPath);"
	if fixed {
		copy = "    NodeFileSystem.copyFileSync(sourcePath, slipPath, NodeFileSystem.constants.COPYFILE_EXCL);"
	}
	return concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"export function fileSlip(archive: string, sourcePath: string, day: string, member: string): string {",
		"    const dayDirectory = NodePath.join(archive, day);",
		"    if(!NodeFileSystem.existsSync(dayDirectory)) {",
		"        NodeFileSystem.mkdirSync(dayDirectory, { recursive: true });",
		"    }",
		"",
		"    let loan = 1;",
		"    let slipName: string;",
		"    do {",
		"        slipName = `${day}-${member}-${loan.toString().padStart(2, '0')}.pdf`;",
		"        loan++;",
		"    } while(NodeFileSystem.existsSync(NodePath.join(dayDirectory, slipName)));",
		"",
		"    const slipPath = NodePath.join(dayDirectory, slipName);",
		copy,
		"    return slipPath;",
		"}",
	)
}

// concurrencyNoCheckThenWriteProductPhoto saves a product's photo: the check reads `${photoName}.webp`
// directly and the write reads it through two `const`s, and the write is sharp's `toFile`. Fixed, the
// encode goes to a buffer that is written with `flag: 'wx'`.
func concurrencyNoCheckThenWriteProductPhoto(fixed bool) string {
	write := "    await sharp(sourcePath).webp({ quality: 90 }).toFile(photoPath);"
	if fixed {
		write = "    NodeFileSystem.writeFileSync(photoPath, encoded, { flag: 'wx' });"
	}
	return concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"import sharp from 'sharp';",
		"interface PhotoInput { sourcePath: string; encoded: Uint8Array }",
		"export async function addPhoto(directory: string, product: string, input: PhotoInput): Promise<string> {",
		"    const { sourcePath, encoded } = input;",
		"    let photo = 1;",
		"    let photoName: string;",
		"    do {",
		"        photoName = `${product}-${photo.toString().padStart(2, '0')}`;",
		"        photo++;",
		"    } while(NodeFileSystem.existsSync(NodePath.join(directory, `${photoName}.webp`)));",
		"",
		"    const webpName = `${photoName}.webp`;",
		"    const photoPath = NodePath.join(directory, webpName);",
		"    void encoded;",
		write,
		"    return photoPath;",
		"}",
	)
}

// Whole functions, before and after the fix. Each before-shape is one finding on the check; each
// after-shape, whose write refuses a name that is taken, is silent.
func TestConcurrencyNoCheckThenWriteWholeFunctions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name      string
		before    string
		after     string
		wantSpan  string
		wantWrite string
	}{
		{
			"a candidate path in the loop body",
			concurrencyNoCheckThenWriteBookCover(false),
			concurrencyNoCheckThenWriteBookCover(true),
			"NodeFileSystemPromises.access(candidate)",
			"writeFile",
		},
		{
			"a download between the loop and the write",
			concurrencyNoCheckThenWriteLectureVideo(false),
			concurrencyNoCheckThenWriteLectureVideo(true),
			"NodeFileSystemPromises.access(NodePath.join(lectureDirectory, `${part}.mp4`))",
			"writeFile",
		},
		{
			"a synchronous write under a built name",
			concurrencyNoCheckThenWriteForecastRevision(false),
			concurrencyNoCheckThenWriteForecastRevision(true),
			"NodeFileSystem.existsSync(NodePath.join(dayDirectory, revisionName))",
			"writeFileSync",
		},
		{
			"a synchronous copy",
			concurrencyNoCheckThenWriteLoanSlip(false),
			concurrencyNoCheckThenWriteLoanSlip(true),
			"NodeFileSystem.existsSync(NodePath.join(dayDirectory, slipName))",
			"copyFileSync",
		},
		{
			"a sharp encode",
			concurrencyNoCheckThenWriteProductPhoto(false),
			concurrencyNoCheckThenWriteProductPhoto(true),
			"NodeFileSystem.existsSync(NodePath.join(directory, `${photoName}.webp`))",
			"toFile",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, testCase.before)
			concurrencyNoCheckThenWriteExpect(
				test,
				result,
				testCase.before,
				[]string{testCase.wantSpan},
				testCase.wantWrite,
			)
			rule_testing.ExpectClean(
				test,
				concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, testCase.after),
			)
		})
	}
}

// Two more whole functions, before only: the loop inside a parallel `map` callback, and a `copyFile` write.
func TestConcurrencyNoCheckThenWriteWholeFunctionsBeforeTheFix(test *testing.T) {
	test.Parallel()

	result := concurrencyNoCheckThenWriteRun(
		test,
		concurrencyNoCheckThenWriteNodeTypes,
		concurrencyNoCheckThenWritePageScans,
	)
	concurrencyNoCheckThenWriteExpect(test, result, concurrencyNoCheckThenWritePageScans,
		[]string{"NodeFileSystemPromises.access(NodePath.join(bookDirectory, `${page}.png`))"}, "writeFile")

	result = concurrencyNoCheckThenWriteRun(
		test,
		concurrencyNoCheckThenWriteNodeTypes,
		concurrencyNoCheckThenWriteReceipt,
	)
	concurrencyNoCheckThenWriteExpect(test, result, concurrencyNoCheckThenWriteReceipt,
		[]string{"NodeFileSystemPromises.access(NodePath.join(orderDirectory, `${receiptNumber}.pdf`))"}, "copyFile")
}

// concurrencyNoCheckThenWriteShape is one function body over a directory, a counter `index` and bytes,
// with Node's API imported every way the rule must resolve.
func concurrencyNoCheckThenWriteShape(lines ...string) string {
	return concurrencyNoCheckThenWriteSource(append([]string{
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodeFileSystemPromises from 'node:fs/promises';",
		"import { access, writeFile } from 'node:fs/promises';",
		"import * as NodePath from 'node:path';",
		"declare function delay(milliseconds: number): Promise<void>;",
		"declare function later(callback: () => void): void;",
		"export async function save(directory: string, bytes: Uint8Array, options: { flag: string }, items: string[]): Promise<void> {",
		"    let index = 0;",
	}, append(lines, "}")...)...)
}

func TestConcurrencyNoCheckThenWriteFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name      string
		lines     []string
		wantSpan  string
		wantWrite string
	}{
		{"a while condition, then writeFileSync", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) {",
			"        index++;",
			"    }",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}, "NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))", "writeFileSync"},
		{"a for condition, with the counter in the incrementor", []string{
			"    for(; NodeFileSystem.existsSync(directory + '/' + index + '.png'); index += 1) {}",
			"    NodeFileSystem.writeFileSync(directory + '/' + index + '.png', bytes, 'utf8');",
		}, "NodeFileSystem.existsSync(directory + '/' + index + '.png')", "writeFileSync"},
		{"named imports of the promise API", []string{
			"    for(;;) {",
			"        try {",
			"            await access(`${directory}/${index}.png`);",
			"            index++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(`${directory}/${index}.png`, bytes, { flag: 'w' });",
		}, "access(`${directory}/${index}.png`)", "writeFile"},
		{"fs.promises through the callback module", []string{
			"    while(true) {",
			"        try {",
			"            await NodeFileSystem.promises.stat(NodePath.join(directory, `${index}.png`));",
			"            ++index;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await NodeFileSystem.promises.rename(NodePath.join(directory, 'temporary'), NodePath.join(directory, `${index}.png`));",
		}, "NodeFileSystem.promises.stat(NodePath.join(directory, `${index}.png`))", "rename"},
		{"a synchronous throwing check, then a stream", []string{
			"    while(true) {",
			"        try {",
			"            NodeFileSystem.accessSync(NodePath.join(directory, `${index}.log`));",
			"            index++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    NodeFileSystem.createWriteStream(NodePath.join(directory, `${index}.log`), { flags: 'a' }).end();",
		}, "NodeFileSystem.accessSync(NodePath.join(directory, `${index}.log`))", "createWriteStream"},
		{"the write in a branch after the loop", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    if(bytes.length > 0) {",
			"        NodeFileSystem.renameSync(NodePath.join(directory, 'temporary'), NodePath.join(directory, `${index}.png`));",
			"    }",
		}, "NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))", "renameSync"},
		{"the loop in a branch, the write after it", []string{
			"    if(bytes.length > 0) {",
			"        while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    }",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}, "NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))", "writeFileSync"},
		{"a counter written again inside the loop before the check, the write after the loop", []string{
			"    while(true) {",
			"        index++;",
			"        try {",
			"            await access(NodePath.join(directory, `${index}.png`));",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}, "access(NodePath.join(directory, `${index}.png`))", "writeFile"},
		{"an await between the loop and the write, a write in a nested loop after it", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    await delay(10);",
			"    for(const item of items) {",
			"        NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), item);",
			"    }",
		}, "NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))", "writeFileSync"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sourceText := concurrencyNoCheckThenWriteShape(testCase.lines...)
			result := concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, sourceText)
			concurrencyNoCheckThenWriteExpect(test, result, sourceText, []string{testCase.wantSpan}, testCase.wantWrite)
		})
	}
}

// `@types/node` 20 declares the API under `fs` and re-exports it as `node:fs`; the same import still
// resolves to Node's declaration.
func TestConcurrencyNoCheckThenWriteFiresOnOlderNodeTypes(test *testing.T) {
	test.Parallel()

	sourceText := concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"export function save(directory: string, bytes: Uint8Array): void {",
		"    let index = 0;",
		"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
		"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		"}",
	)
	result := concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteOlderNodeTypes, sourceText)
	concurrencyNoCheckThenWriteExpect(test, result, sourceText,
		[]string{"NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))"}, "writeFileSync")
}

func TestConcurrencyNoCheckThenWriteStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"a wait for a lock to go away, no counter", []string{
			"    const lockPath = NodePath.join(directory, 'lock');",
			"    while(NodeFileSystem.existsSync(lockPath)) {",
			"        await delay(100);",
			"    }",
			"    NodeFileSystem.writeFileSync(lockPath, bytes);",
		}},
		{"the write claims with wx", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes, { flag: 'wx' });",
		}},
		{"options the source does not show", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes, options);",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes, { ...options });",
		}},
		{"a stream opened with wx", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.log`))) index++;",
			"    NodeFileSystem.createWriteStream(NodePath.join(directory, `${index}.log`), { flags: 'wx' }).end();",
		}},
		{"a copy with a mode", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.copyFileSync('source.png', NodePath.join(directory, `${index}.png`), NodeFileSystem.constants.COPYFILE_EXCL);",
		}},
		{"a write to a different path", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.json`), bytes);",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}`, 'png'), bytes);",
		}},
		{"the counter moves between the loop and the write", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"the counter moves through a cast between the loop and the write", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    (index as number)++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"the counter is written from a nested function", []string{
			"    later(() => { index = 0; });",
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"the write in a callback after the loop", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    later(() => NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes));",
		}},
		{"the write before the loop", []string{
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
		}},
		{"the write in the other branch", []string{
			"    if(bytes.length > 0) {",
			"        while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    }",
			"    else {",
			"        NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
			"    }",
		}},
		{"the write past an enclosing loop", []string{
			"    for(const item of items) {",
			"        while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"        void item;",
			"    }",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"the loop stops on a name that exists", []string{
			"    while(!NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a check that does not throw on a missing name", []string{
			"    while(true) {",
			"        try {",
			"            NodeFileSystem.statSync(NodePath.join(directory, `${index}.png`), { throwIfNoEntry: false });",
			"            index++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a promise check that is not awaited", []string{
			"    while(true) {",
			"        try {",
			"            access(NodePath.join(directory, `${index}.png`));",
			"            index++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a catch that does more than break", []string{
			"    while(true) {",
			"        try {",
			"            await access(NodePath.join(directory, `${index}.png`));",
			"            index++;",
			"        }",
			"        catch {",
			"            index++;",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a try with a finally", []string{
			"    while(true) {",
			"        try {",
			"            await access(NodePath.join(directory, `${index}.png`));",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"        finally {",
			"            index++;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"something else in the try that can throw", []string{
			"    while(true) {",
			"        try {",
			"            await access(NodePath.join(directory, `${index}.png`));",
			"            await delay(10);",
			"            index++;",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a loop-body const read before the counter moved", []string{
			"    while(true) {",
			"        const candidate = NodePath.join(directory, `${index}.png`);",
			"        index++;",
			"        try {",
			"            await access(candidate);",
			"        }",
			"        catch {",
			"            break;",
			"        }",
			"    }",
			"    await writeFile(NodePath.join(directory, `${index}.png`), bytes);",
		}},
		{"a const from before the loop, spelled out on the other side", []string{
			"    const first = NodePath.join(directory, `${index}.png`);",
			"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(first, bytes);",
		}},
		{"a path read through a property", []string{
			"    while(NodeFileSystem.existsSync(NodePath.join(options.flag, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.join(options.flag, `${index}.png`), bytes);",
		}},
		{"path.resolve, which reads the working directory", []string{
			"    while(NodeFileSystem.existsSync(NodePath.resolve(directory, `${index}.png`))) index++;",
			"    NodeFileSystem.writeFileSync(NodePath.resolve(directory, `${index}.png`), bytes);",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := concurrencyNoCheckThenWriteRun(
				test,
				concurrencyNoCheckThenWriteNodeTypes,
				concurrencyNoCheckThenWriteShape(testCase.lines...),
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A project's own `existsSync` is not Node's, whatever its name.
func TestConcurrencyNoCheckThenWriteStaysSilentOnALookalikeCheck(test *testing.T) {
	test.Parallel()

	sourceText := concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"declare function existsSync(path: string): boolean;",
		"export function save(directory: string, bytes: Uint8Array): void {",
		"    let index = 0;",
		"    while(existsSync(NodePath.join(directory, `${index}.png`))) index++;",
		"    NodeFileSystem.writeFileSync(NodePath.join(directory, `${index}.png`), bytes);",
		"}",
	)
	rule_testing.ExpectClean(
		test,
		concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, sourceText),
	)
}

// A `toFile` that is not sharp's is not matched, even in a file that imports sharp.
func TestConcurrencyNoCheckThenWriteStaysSilentOnALookalikeToFile(test *testing.T) {
	test.Parallel()

	sourceText := concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystem from 'node:fs';",
		"import * as NodePath from 'node:path';",
		"import sharp from 'sharp';",
		"declare const image: { toFile(path: string): Promise<void> };",
		"export async function save(directory: string): Promise<void> {",
		"    let index = 0;",
		"    while(NodeFileSystem.existsSync(NodePath.join(directory, `${index}.webp`))) index++;",
		"    await image.toFile(NodePath.join(directory, `${index}.webp`));",
		"    void sharp;",
		"}",
	)
	rule_testing.ExpectClean(
		test,
		concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, sourceText),
	)
}

// The cover saver with its fields read in place is a missed finding by decision: its path reads
// `input.shelfDirectory` and `input.extension`, and a property can be changed by anything else holding
// `input` during the `await` between the check and the write, so the rule cannot prove the two paths
// equal. It fires once the fields are read into locals (concurrencyNoCheckThenWriteBookCover).
func TestConcurrencyNoCheckThenWriteMissesPropertyReads(test *testing.T) {
	test.Parallel()

	sourceText := concurrencyNoCheckThenWriteSource(
		"import * as NodeFileSystemPromises from 'node:fs/promises';",
		"import * as NodePath from 'node:path';",
		"interface CoverInput { shelfDirectory: string; image: Uint8Array; extension: string }",
		"export async function saveCover(input: CoverInput): Promise<string> {",
		"    await NodeFileSystemPromises.mkdir(input.shelfDirectory, { recursive: true });",
		"",
		"    let coverNumber = 0;",
		"    while(true) {",
		"        const candidate = NodePath.join(input.shelfDirectory, `${coverNumber}.${input.extension}`);",
		"        try {",
		"            await NodeFileSystemPromises.access(candidate);",
		"            coverNumber++;",
		"        }",
		"        catch {",
		"            break;",
		"        }",
		"    }",
		"    const coverPath = NodePath.join(input.shelfDirectory, `${coverNumber}.${input.extension}`);",
		"    await NodeFileSystemPromises.writeFile(coverPath, input.image);",
		"    return coverPath;",
		"}",
	)
	rule_testing.ExpectClean(
		test,
		concurrencyNoCheckThenWriteRun(test, concurrencyNoCheckThenWriteNodeTypes, sourceText),
	)
}
