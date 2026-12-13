package driver

import "testing"

// Joining two summaries' placed packages sums the checked and the cached each, and is nil only while neither summary
// has placed packages, so a footer over several projects says every one of them and a root with none says nothing
// (#qabzp0w).
func TestJoinedPlacedPackagesSumEachCount(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		placed *placedPackagesUse
		other  *placedPackagesUse
		want   *placedPackagesUse
	}{
		{"both nil", nil, nil, nil},
		{"only the first", &placedPackagesUse{Checked: 1, Cached: 2}, nil, &placedPackagesUse{Checked: 1, Cached: 2}},
		{"only the other", nil, &placedPackagesUse{Checked: 3, Cached: 4}, &placedPackagesUse{Checked: 3, Cached: 4}},
		{
			"both checked",
			&placedPackagesUse{Checked: 1},
			&placedPackagesUse{Checked: 2},
			&placedPackagesUse{Checked: 3},
		},
		{"both cached", &placedPackagesUse{Cached: 1}, &placedPackagesUse{Cached: 2}, &placedPackagesUse{Cached: 3}},
		{
			"both set",
			&placedPackagesUse{Checked: 1, Cached: 2},
			&placedPackagesUse{Checked: 3, Cached: 4},
			&placedPackagesUse{Checked: 4, Cached: 6},
		},
	} {
		got := row.placed.joined(row.other)
		switch {
		case row.want == nil && got != nil:
			test.Errorf("%s: joined is %+v, want nil", row.name, *got)
		case row.want != nil && (got == nil || *got != *row.want):
			test.Errorf("%s: joined is %+v, want %+v", row.name, got, *row.want)
		}
	}
}
