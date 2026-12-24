`cohere --lint` on Swift code that doesn't type-check now exits 1, even when it finds nothing (#qbwphz7). Some rules ask
the compiler what a name means, and in broken code it can't say, so those rules found nothing and the run came out
clean. Each file with an error, and each that uses something declared in one, is now left out by those rules and said so
in one line: "3 Swift files not judged by the typed rules, since the code there, or code it uses, doesn't type-check;
`cohere --types` shows why". Every other rule still checks those files, `--verbose` names them, and `--json` lists them
under `gaps.notJudged`. Two more cases read the same way, where they used to say cohere-swift could not finish the file:
when the check those rules need never started or failed, and when cohere can't tell which modules are your own.
