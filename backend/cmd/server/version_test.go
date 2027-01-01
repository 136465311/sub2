package main

import (
	"strings"
	"testing"
)

func TestResolveDisplayVersion(t *testing.T) {
	tests := []struct {
		name, official, injected, want string
	}{
		{"official beats deployment hash", "0.2.34\n", "cb2d4881", "0.2.34"},
		{"official beats custom semantic version", "0.2.34", "9.9.9-custom", "0.2.34"},
		{"official beats older build argument", "0.2.34", "0.2.33", "0.2.34"},
		{"strip one release prefix", " v0.2.34\r\n", "vcb2d4881", "0.2.34"},
		{"official prerelease", "v1.2.3-rc.2+build.7", "cb2d4881", "1.2.3-rc.2+build.7"},
		{"valid fallback only if official unavailable", "", " v0.2.34 ", "0.2.34"},
		{"invalid official with release fallback", "invalid", "0.2.34", "0.2.34"},
		{"never display commit as version", "", "cb2d4881", "0.0.0-dev"},
		{"never display deployment label", "", "deploy-cb2d4881", "0.0.0-dev"},
		{"reject abbreviated version", "", "0.2", "0.0.0-dev"},
		{"reject leading zero", "", "01.2.3", "0.0.0-dev"},
		{"reject numeric prerelease leading zero", "", "1.2.3-rc.01", "0.0.0-dev"},
		{"allow alphanumeric prerelease leading zero", "", "1.2.3-rc.01a", "1.2.3-rc.01a"},
		{"reject repeated prefix", "", "vv0.2.34", "0.0.0-dev"},
		{"empty development fallback", " \n", "", "0.0.0-dev"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveDisplayVersion(test.official, test.injected); got != test.want {
				t.Fatalf("resolveDisplayVersion(%q, %q)=%q; want %q", test.official, test.injected, got, test.want)
			}
		})
	}
}

func TestOfficialVersionInitializationKeepsCommitSeparate(t *testing.T) {
	want := strings.TrimPrefix(strings.TrimSpace(embeddedVersion), "v")
	if got := resolveDisplayVersion(embeddedVersion, "cb2d4881"); got != want {
		t.Fatalf("official embedded version=%q; got %q", want, got)
	}
	if Version != want {
		t.Fatalf("initialized public version=%q; want embedded official %q", Version, want)
	}
	commit := Commit
	_ = resolveDisplayVersion(embeddedVersion, "cb2d4881")
	if Commit != commit {
		t.Fatal("display version resolution changed the independent commit field")
	}
}
