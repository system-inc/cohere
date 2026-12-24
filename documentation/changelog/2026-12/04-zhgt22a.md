A TypeScript run whose fixes are held, while an import, reference or types entry resolves to nothing, says how
much it holds: the footer reads `⚠ 🪄 lint and fixes held on 812 files, not counted while 4 inputs resolve to
nothing (apple/appkit/view, …)`, or `fixes held` when lint ran, and `--json`'s `gaps.held` carries the files held,
whether lint was, and each input with the file that asks for it, in place of `gaps.fixesHeld`. A hold fails the
run, so a small count is never read as the project's whole one (#zhgt22a).
