An Xcode project whose product has another name than its target no longer misses findings (#esapaab). A target `App`
with `PRODUCT_NAME` set to `Capture` compiles into a module named `Capture`, and cohere read that name from the last
build Xcode described. On Xcode 26.6 it never found that description, and on any Xcode the description held only the
target built last and what it depends on. A module it didn't name was taken for somebody else's, so
`correctness-no-default-for-owned-enum` found nothing in that target's enums and the run still said it was complete. The
rules for shell commands and SQL text ask the same question. Expect findings there that were always due. cohere now reads
the name from the compiler's index, which holds every target, and when no record names a target's module, each file a
rule had to ask about is reported as not checked by that rule, with why.

Three answers cohere gave on Xcode 26.6 (Swift 6.3) now match what it gives on Swift 6.4 (#esapaab). A package that can't
be checked under `--no-fix` because its Package.resolved isn't committed says so and says what to do, where it said only
"No build description". And a package that `swift build` has already built no longer has the build's generated files
named as Swift files nothing checked when its `.gitignore` leaves out `.build`: SwiftPM 6.3 doesn't mark that folder as a
cache, so cohere now also knows it by the record SwiftPM keeps there. And a compiler warning keeps its name, such as
`#no-usage`, in the run right after a small edit, where it had none.
