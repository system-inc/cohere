# `no-control-regex`

|                        |                |
| ---------------------- | -------------- |
| **Recommendation**     | **Strong Yes** |
| Violations in ahra     | none           |
| Plugin                 | `eslint core`  |
| Auto-fixable           | no             |
| Needs type information | no             |

## Where cohere differs from ESLint

cohere takes an option ESLint does not: `allowedEscapes`, a list of control characters a pattern may write as a hexadecimal or unicode escape (`\x1b`, `\u001b`, `\u{1b}` under the `u` flag). Each entry is one character from U+0000 to U+001F, written in JSON as `"\u001b"`, and an entry that is anything else refuses the config at load. ESLint's schema is `[]`, so cohere accepts the option element through a declared extension (`option_schema.Extensions`), and any other key in it is still refused.

The reason is terminal protocols. Every control sequence opens with ESC and a string sequence can close with BEL, so a pattern that parses or strips them writes `\x1b` and `\x07` because matching them is its job, not by mistake. nexus had six such patterns (TerminalColor and StandardInputEvents), each carrying a disable that said exactly that. The Structure and Base sets allow ESC and BEL (#1yv9y6z); `cohere:typescript` and every other set allow nothing, as ESLint does.

The allowance names an escape, so the same character written raw, a literal ESC byte between the slashes, still reports with it set. The reason to allow ESC is a pattern that reads as `\x1b`, and a raw one reads as nothing; write the escape instead.

The allowance is by value and narrow: a pattern holding an allowed escape beside another control character still reports and names only the other one, and a class range is allowed only when every control character it covers is allowed, so `[\x07-\x1b]` still reports with both endpoints allowed. ESLint's own configuration has no way to say this, so a project running both linters keeps its disable on the ESLint side or states the difference in its parity list.

Without the option, cohere reports what ESLint reports in a literal: a hexadecimal or unicode escape of a control character, and the control character written raw, named as `\x1b` as ESLint names it. A class range reports when either endpoint does, each judged by its own spelling, so `[\t-\x1f]` reports for its upper endpoint. ESLint names each endpoint it reports, and cohere names the range as written, `\t-\x1f`, in its one finding for the pattern.

cohere reads regular expression literals only. A pattern handed to `new RegExp(...)` as a string is not read by this port, so neither the rule nor the option applies there.

## What it checks

Disallow control characters in regular expressions

## Why this recommendation

A control code written by number is almost always a typo for the text that spells it, and the rare pattern that matches one on purpose says so once, in configuration, rather than at every site.

## What fixing looks like

Not auto-fixable. Write the characters the pattern meant to match, or, for a protocol built on a control character, name it in `allowedEscapes`.
