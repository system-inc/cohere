Go code that assigns to a blank in parentheses, as `for key, (_) = range values` does, is linted whole. The builder that
many Go rules read a package through panicked on it, so none of those rules ran on that package and the run said it was
incomplete (#qca0fjc).
