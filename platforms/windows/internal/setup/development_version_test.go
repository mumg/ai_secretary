package setup

import "testing"

func TestDevelopmentBuildVersionKeepsReleaseComparison(t *testing.T) {
	for _, v := range []string{"1.2.3+dev.20261030123456", "1.2.3"} {
		p, err := versionParts(v)
		if err != nil || p != [3]uint64{1, 2, 3} {
			t.Fatal(v, p, err)
		}
	}
	for _, v := range []string{"1.2.3+dev.evil", "1.2.3+other.20261030123456", "1.2.3+dev.20261030123456.extra"} {
		if _, err := versionParts(v); err == nil {
			t.Fatal("invalid build version accepted", v)
		}
	}
	if down, err := downgrade("1.2.4", "1.2.3+dev.20261030123456"); err != nil || down {
		t.Fatal("development build blocks a later stable release", down, err)
	}
}
