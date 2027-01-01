package main

import (
	"regexp"
	"strings"
)

var releaseVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// The official release workflow writes its selected tag into the embedded
// VERSION file before building. Keep that source of truth for public settings,
// update comparisons and the sidebar badge, even when ldflags contains a SHA.
func resolveDisplayVersion(official, injected string) string {
	for _, raw := range []string{official, injected} {
		version := strings.TrimPrefix(strings.TrimSpace(raw), "v")
		if !releaseVersionPattern.MatchString(version) {
			continue
		}
		// Numeric pre-release identifiers cannot have leading zeroes.
		core := strings.SplitN(version, "+", 2)[0]
		parts := strings.SplitN(core, "-", 2)
		valid := true
		if len(parts) == 2 {
			for _, identifier := range strings.Split(parts[1], ".") {
				if len(identifier) > 1 && identifier[0] == '0' && strings.Trim(identifier, "0123456789") == "" {
					valid = false
					break
				}
			}
		}
		if valid {
			return version
		}
	}
	return "0.0.0-dev"
}
