package mapped_module

import "testing"

// NameOf reads a file's name through the program's `paths` the other way, so a house library's file is known by where
// the program reaches the library, whatever folder holds the checkout (#cqzwpnc).
func TestNameThroughReadsPathsTheOtherWay(test *testing.T) {
	test.Parallel()

	rows := []struct {
		name          string
		pattern       string
		targets       []string
		caseSensitive bool
		namePrefix    string
		stem          string
		want          string
		wantMapped    bool
	}{
		{"a vendored nexus file", "@nexus/*", []string{"./libraries/nexus/*"}, true, "@nexus/",
			"/work/project/libraries/nexus/source/Clock", "@nexus/source/Clock", true},
		{"a project file under a folder named nexus", "@nexus/*", []string{"./libraries/nexus/*"}, true, "@nexus/",
			"/work/project/source/nexus/source/Clock", "", false},
		{"nexus's own checkout mapping itself", "@nexus/*", []string{"./*"}, true, "@nexus/source/localization/",
			"/work/project/source/localization/Locale", "@nexus/source/localization/Locale", true},
		{"a project file the key maps no folder of", "@nexus/*", []string{"./libraries/nexus/*"}, true, "@nexus/",
			"/work/project/source/Thing", "", false},
		{"a name outside the prefix asked", "@nexus/*", []string{"./libraries/nexus/*"}, true,
			"@nexus/source/localization/", "/work/project/libraries/nexus/source/Clock", "", false},
		{"another key's library", "@structure/*", []string{"./libraries/structure/*"}, true, "@nexus/",
			"/work/project/libraries/structure/source/Thing", "", false},
		{"a key with no wildcard", "@nexus/clock", []string{"./libraries/nexus/source/Clock"}, true, "@nexus/",
			"/work/project/libraries/nexus/source/Clock", "@nexus/clock", true},
		{"a host that ignores case", "@nexus/*", []string{"./libraries/nexus/*"}, false, "@nexus/",
			"/work/project/Libraries/Nexus/source/Clock", "@nexus/source/Clock", true},
	}
	for _, row := range rows {
		got, mapped := nameThrough(row.pattern, row.targets, "/work/project", row.caseSensitive, row.namePrefix,
			row.stem)
		if got != row.want || mapped != row.wantMapped {
			test.Errorf("%s: nameThrough = %q, %t, want %q, %t", row.name, got, mapped, row.want, row.wantMapped)
		}
	}
}
