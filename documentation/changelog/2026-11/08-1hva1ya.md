The footer's checked count is the files a phase examined, never the files in scope. A Swift project whose
files had no compiler record, with lint not run, read
`1 type error (13 checked) • ⚠ 13 files nothing checked`, and now reads no checked count beside the gap, which
stays on the line even when a phase did not run. A replay's cached count is what the recorded run checked or
cached, not every file in scope.
