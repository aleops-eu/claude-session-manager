package session

import (
	"sort"
	"strings"
)

// Column identifies a sortable list column.
type Column int

const (
	ColID Column = iota
	ColName
	ColPath
	ColModel
	ColCreated
	ColModified
	ColGit
	ColSize
	ColMessages
)

func displayName(s Session) string {
	if s.Name != "" {
		return s.Name
	}
	return s.Meta.FirstPrompt
}

// SortBy sorts s in place by col (stable, ID as tie-breaker).
func SortBy(s []Session, col Column, desc bool) {
	cmp := func(a, b Session) int {
		switch col {
		case ColID:
			return strings.Compare(a.ID, b.ID)
		case ColName:
			return strings.Compare(strings.ToLower(displayName(a)), strings.ToLower(displayName(b)))
		case ColPath:
			return strings.Compare(strings.ToLower(a.Root), strings.ToLower(b.Root))
		case ColModel:
			return strings.Compare(a.Meta.LastModel, b.Meta.LastModel)
		case ColCreated:
			return a.Meta.Created.Compare(b.Meta.Created)
		case ColModified:
			return a.Meta.Modified.Compare(b.Meta.Modified)
		case ColGit:
			return b2i(a.HasGit) - b2i(b.HasGit)
		case ColSize:
			return int64cmp(a.Size, b.Size)
		case ColMessages:
			return a.Meta.Messages - b.Meta.Messages
		}
		return 0
	}
	sort.SliceStable(s, func(i, j int) bool {
		c := cmp(s[i], s[j])
		if c == 0 {
			return s[i].ID < s[j].ID
		}
		if desc {
			return c > 0
		}
		return c < 0
	})
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func int64cmp(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
