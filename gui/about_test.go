package main

import (
	"strings"
	"testing"
)

func TestAboutTextShowsVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"
	if got := aboutText(); !strings.HasPrefix(got, "Version 1.2.3\n") {
		t.Errorf("about = %q", got)
	}
}
