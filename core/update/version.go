package update

import (
	"errors"
	"fmt"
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

// ErrNotNewer means the release offered is not newer than the running
// version, so installing it would be a no-op or a downgrade.
var ErrNotNewer = errors.New("not newer than the running version")

// checkNewer returns an ErrNotNewer error unless latest is newer than current.
func checkNewer(latest, current string) error {
	switch {
	case !CanCheck(current):
		return fmt.Errorf("%w: %s is a development build", ErrNotNewer, current)
	case Newer(latest, current):
		return nil
	case !CanCheck(latest):
		return fmt.Errorf("%w: invalid release version %q", ErrNotNewer, latest)
	case Newer(current, latest):
		return fmt.Errorf("%w: %s is older than %s", ErrNotNewer, latest, current)
	}
	return fmt.Errorf("%w: already up to date (%s)", ErrNotNewer, current)
}
