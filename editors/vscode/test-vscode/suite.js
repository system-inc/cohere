'use strict';

// Runs inside a real VS Code's extension host, started by run.js with the cohere .vsix installed into an
// empty profile. It saves files the way a person does and reads the result from disk.
//
// COHERE_GATE_CASE picks the case:
//   present  saves a misformatted probe in COHERE_GATE_FOLDER and requires the bytes on disk to equal
//            what `cohere --fix --format` writes for the same text, and to differ from what was typed.
//   absent   saves a file where no cohere can be found and requires it saved as typed. The message is
//            shown by VS Code, which offers no way to read a notification back, so its wording is held
//            by cohere-format.test.js and its look by a person.
//   go       in a Go module, saves a misformatted Go file and requires it handed to cohere and saved as gofmt
//            prints it, then a TypeScript file, which cohere is handed and cohere-go declines there,
//            and requires it saved as typed. COHERE_GATE_LOG holds each command line cohere ran with. That
//            the decline shows no message is held by cohere-format.test.js, for the same reason.

const NodeAssert = require('node:assert/strict');
const NodeChildProcess = require('node:child_process');
const NodeFileSystem = require('node:fs');
const NodePath = require('node:path');
const Vscode = require('vscode');

// Misformatted on purpose, with a lint fix in it (`let` that is never reassigned), so a save that only
// formatted, or only fixed, would not match the gate.
const typed = 'export function cohereVscodeGateProbe(): number {\n  let   first = 1\n    return first }\n';

// A Go file misformatted on purpose, which gofmt would change, and gofmt's output of it.
const typedGo = 'package probe\nfunc  Value( ) int { return 1 }\n';
const formattedGo = 'package probe\n\nfunc Value() int { return 1 }\n';

async function saveAsTyped(filePath, text = typed) {
    NodeFileSystem.writeFileSync(filePath, '');
    const document = await Vscode.workspace.openTextDocument(filePath);
    await Vscode.window.showTextDocument(document);
    const edit = new Vscode.WorkspaceEdit();
    edit.insert(document.uri, new Vscode.Position(0, 0), text);
    NodeAssert.ok(await Vscode.workspace.applyEdit(edit), 'the edit was not applied');
    const formatter = Vscode.workspace.getConfiguration('editor', document).get('defaultFormatter');
    NodeAssert.equal(formatter, 'system-inc.cohere', `${document.languageId} files here are formatted by ${formatter}`);
    // Cmd+S: the save a person makes, with the active editor's save participants.
    await Vscode.commands.executeCommand('workbench.action.files.save');
    NodeAssert.ok(!document.isDirty, 'the save did not happen');
    return NodeFileSystem.readFileSync(filePath, 'utf8');
}

async function run() {
    const extension = Vscode.extensions.getExtension('system-inc.cohere');
    NodeAssert.ok(extension !== undefined, 'system-inc.cohere is not installed');
    NodeAssert.ok(
        extension.extensionPath.startsWith(process.env.COHERE_GATE_EXTENSIONS),
        `system-inc.cohere was loaded from ${extension.extensionPath}, not from the profile the .vsix was installed into`,
    );
    await extension.activate();

    const folder = process.env.COHERE_GATE_FOLDER;
    const probe = NodePath.join(folder, process.env.COHERE_GATE_PROBE);

    if(process.env.COHERE_GATE_CASE === 'present') {
        try {
            const saved = await saveAsTyped(probe);
            NodeAssert.notEqual(saved, typed, 'the save left the file as typed, so nothing formatted it');

            // The gate, on the same text at the same path.
            NodeFileSystem.writeFileSync(probe, typed);
            const environment = { ...process.env };
            delete environment.COHERE_BINARY;
            const gate = NodeChildProcess.spawnSync(process.env.COHERE_GATE_BINARY, ['--fix', '--format', probe], {
                cwd: folder,
                encoding: 'utf8',
                env: environment,
                timeout: 600000,
            });
            NodeAssert.equal(gate.status, 0, gate.stdout + gate.stderr);
            const written = NodeFileSystem.readFileSync(probe, 'utf8');
            NodeAssert.equal(saved, written, 'the save and the gate wrote different bytes');
            console.log(
                `cohere gate: present: the save wrote ${Buffer.byteLength(saved)} bytes, identical to cohere --fix --format`,
            );
        }
        finally {
            NodeFileSystem.rmSync(probe, { force: true });
        }
        return;
    }

    if(process.env.COHERE_GATE_CASE === 'go') {
        await checkGoModule(folder, probe);
        return;
    }

    const saved = await saveAsTyped(probe);
    NodeAssert.equal(saved, typed, 'with no cohere, the file did not save as typed');
    console.log('cohere gate: absent: the file saved as typed');
}

// What cohere was run with so far, one command line a line.
function cohereRuns() {
    const log = process.env.COHERE_GATE_LOG;
    return NodeFileSystem.existsSync(log) ? NodeFileSystem.readFileSync(log, 'utf8') : '';
}

async function checkGoModule(folder, probe) {
    const goProbe = NodePath.join(folder, 'main.go');
    const savedGo = await saveAsTyped(goProbe, typedGo);
    NodeAssert.ok(cohereRuns().includes(goProbe), `the Go file was never handed to cohere:\n${cohereRuns()}`);
    NodeAssert.equal(savedGo, formattedGo, 'the Go file did not save as gofmt prints it');
    await Vscode.commands.executeCommand('workbench.action.closeActiveEditor');

    const saved = await saveAsTyped(probe);
    NodeAssert.ok(cohereRuns().includes(probe), `the TypeScript file was never handed to cohere:\n${cohereRuns()}`);
    NodeAssert.equal(saved, typed, 'cohere-go declined the TypeScript file, and it did not save as typed');
    console.log(
        'cohere gate: go: the Go file saved as gofmt prints it, and the TypeScript file cohere-go declined saved as typed',
    );
}

module.exports = { run };
