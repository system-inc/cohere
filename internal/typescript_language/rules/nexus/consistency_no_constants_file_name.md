# `nexus/consistency-no-constants-file-name`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `cohere:style`, beside `nexus/consistency-no-utils-file-name` |
| Findings               | 9 in api with Base, 2 in ahra, 0 in www, cohere and adamic on 2026-12-17           |
| Plugin                 | cohere-native, `nexus`                                                             |
| Auto-fixable           | no, deliberately (where each value belongs is a reading of who uses it)            |
| Needs type information | no                                                                                 |

## What it checks

A TypeScript file whose name ends in the word `constants`: `Constants.ts`, `FlexConstants.ts`,
`HealthMetricConstants.tsx`, `health-metric-constants.ts` and `HEALTH_CONSTANTS.ts` are each reported once, at
the file's start. A file of values named for their kind holds values with no home, apart from the code that
gives them their meaning. Each value belongs in the file of its main user, exported from there, so a reader
finds it beside what it means.

The name is cut into words as `nexus/consistency-no-utils-file-name` cuts it, by
`internal/text_rules/file_name_words`: at hyphens, underscores and dots and where the case changes, with the
extension and a dotted role marker (`.test`, `.d`, `.config`) set aside. Only the last word is read, held whole
and in any case (`file_name_words.ConstantsWord`):

- `ConstantsMap.ts` and `constantsLoader.ts` pass, since a name ends in what the file is, a map or a loader.
- `myconstants.ts` passes, since `myconstants` is one word and not the word `constants`.
- `Constant.ts` passes, since a file named for one value is named for it.

Which files are judged is the file-name rules' one answer (`typeScriptFileNameWords`): a file under the
project root, under no folder whose files are someone else's or a test's input (`node_modules`, `vendor`,
`third_party`, `testdata`), whose name is neither a generated file's (`.generated`) nor one Next.js reads or
writes by its exact spelling. With no project root handed in, nothing is judged, as the folder rules judge
nothing then. A folder named `constants` is no file's name, and this rule leaves it alone.

The rule reads only the path, so it declines a file before any node is visited. It takes no options.

## Swift

`internal/documentation_data/SwiftPortVerdicts.json` gives it the verdict `Port`: a `Constants.swift` separates its values
from their meaning as a TypeScript file does, and cohere-swift has no rule for it yet.

Fixtures: `TestConsistencyNoConstantsFileNameFires`, `TestConsistencyNoConstantsFileNameStaysSilent`,
`TestConsistencyNoConstantsFileNameJudgesNothingWithoutARoot`, and `TestConstantsWord` in
`internal/text_rules/file_name_words`.
