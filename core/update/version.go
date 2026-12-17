package update

import (
	"strconv"
	"strings"
)

type semver struct {
	n   [3]int
	pre bool
}

func parseVersion(v string) (semver, bool) {
	var s semver
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		s.pre = v[i] == '-'
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return s, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return s, false
		}
		s.n[i] = n
	}
	return s, true
}

// Newer reports whether latest is a newer x.y.z than current. A prerelease
// current is older than the same release; unparsable input (dev, empty) is
// never newer.
func Newer(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l.n {
		if l.n[i] != c.n[i] {
			return l.n[i] > c.n[i]
		}
	}
	return c.pre && !l.pre
}

// CanCheck reports whether v is a real release version (not dev or empty).
func CanCheck(v string) bool { _, ok := parseVersion(v); return ok }
