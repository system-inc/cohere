package settings_file

import "testing"

// A glob read from a directory below the one it was written from matches each path below that directory exactly
// as the glob matches the same path written from its own (#r1wsj43). Every row is held against Match over paths
// inside and outside prefix, so a rewrite that drops or widens a match fails here.
func TestAGlobReadFromBelowMatchesAsItDoesFromItsOwnDirectory(test *testing.T) {
	test.Parallel()
	paths := []string{
		"generated/Thing.ts", "generated/deep/Thing.ts", "src/Thing.ts", "Thing.ts", "a/Thing.ts", "a/b/Thing.ts",
		"x/a/Thing.ts", "vendor/Cohere.ts", "Thing.tsx",
	}
	for _, row := range []struct {
		pattern, prefix, want string
		reaches               bool
	}{
		{"web/generated/**", "web", "generated/**", true},
		{"src/**", "web", "", false},
		{"web", "web", "", false},
		{"**/generated/**", "web", "**/generated/**", true},
		{"**/a/**", "a", "{**,**/a/**}", true},
		{"*/vendor/*.ts", "web", "vendor/*.ts", true},
		{"{web,api}/generated/**", "web", "generated/**", true},
		{"web/*.{ts,tsx}", "web", "{*.ts,*.tsx}", true},
		{"**", "web/deep", "**", true},
		{"vendor/**", "", "vendor/**", true},
	} {
		test.Run(row.pattern+" from "+row.prefix, func(test *testing.T) {
			test.Parallel()
			below, reaches := GlobBelow(row.pattern, row.prefix)
			if below != row.want || reaches != row.reaches {
				test.Fatalf("got %q, %t, want %q, %t", below, reaches, row.want, row.reaches)
			}
			for _, path := range paths {
				written := path
				if row.prefix != "" {
					written = row.prefix + "/" + path
				}
				if got, want := reaches && Match(below, path), Match(row.pattern, written); got != want {
					test.Errorf("%s: %q matched %t, but %q matches %s %t", path, below, got, row.pattern, written,
						want)
				}
			}
		})
	}
}
