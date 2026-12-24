A rule that crashes while fixes are applied no longer ends the run (#wpgcwea). After a pass of fixes cohere asks the
rules about the text they leave, and a rule that crashed on that text ended the process with exit 2 and a stack trace,
so nothing was fixed, formatted or reported. The run now names the rule and the file, as it does for a rule that crashes
in lint, keeps every other rule's fixes, and exits 1. A save through `--stdin-filepath` is answered with the other
rules' fixes and says the crash on stderr.
