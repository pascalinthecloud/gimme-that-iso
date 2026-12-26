// Package latest picks the newest file matching a versioned file name pattern.
package latest

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Wildcard stands for a version number in a file name.
const Wildcard = "*"

// version matches numbers separated by ".", "-" or "_". Anything with letters is
// excluded on purpose: "debian-*-amd64-netinst.iso" must match neither
// "debian-edu-13.2.0-amd64-netinst.iso" nor a beta or release candidate.
const version = `([0-9]+(?:[._-][0-9]+)*)`

// IsPattern reports whether name contains a version wildcard.
func IsPattern(name string) bool {
	return strings.Contains(name, Wildcard)
}

// Find returns the name with the highest version among those matching pattern.
func Find(pattern string, names []string) (string, error) {
	before, after, ok := strings.Cut(pattern, Wildcard)
	if !ok {
		return "", fmt.Errorf("%q has no %q wildcard", pattern, Wildcard)
	}
	re, err := regexp.Compile("^" + regexp.QuoteMeta(before) + version + regexp.QuoteMeta(after) + "$")
	if err != nil {
		return "", err
	}

	var best, bestVersion string
	for _, name := range names {
		m := re.FindStringSubmatch(name)
		if m != nil && (best == "" || compare(m[1], bestVersion) > 0) {
			best, bestVersion = name, m[1]
		}
	}
	if best == "" {
		return "", fmt.Errorf("no file matches %q", pattern)
	}
	return best, nil
}

// compare orders versions by their numeric components.
func compare(a, b string) int {
	split := func(v string) []string {
		return strings.FieldsFunc(v, func(r rune) bool { return r < '0' || r > '9' })
	}
	return slices.CompareFunc(split(a), split(b), func(x, y string) int {
		// Comparing length first orders numbers of any size without overflow.
		x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
		return cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y))
	})
}
