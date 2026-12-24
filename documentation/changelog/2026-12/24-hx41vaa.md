A rule that crashes while cohere prepares its cache is now named (#hx41vaa). Its findings were right, since the rule
then runs on every file, but nothing said why every run was slower. The run names the rule and the cause as a bug in
cohere, a replay says the same, the footer marks it, and `--json` lists it under `gaps.cacheCrashes`. The run passes or
fails as it would have, with a cache or without one.
