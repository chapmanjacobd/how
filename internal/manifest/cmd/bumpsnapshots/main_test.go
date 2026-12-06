package main

import (
	"strings"
	"testing"
)

func TestReplaceSnapshotsRewritesBothPins(t *testing.T) {
	manifest := []byte(`package manifest

var TldrSnapshot = Snapshot{
	Revision: "old-tldr",
	URL:      "https://example.com/old-tldr",
	SHA256:   "old",
	Size:     1,
}

var CheatSnapshot = Snapshot{
	Revision: "old-cheat",
	URL:      "https://example.com/old-cheat",
	SHA256:   "old",
	Size:     2,
}
`)
	tldr := snapshot{
		revision: "new-tldr",
		url:      "https://example.com/new-tldr",
		sha256:   "abc123",
		size:     42,
	}
	cheat := snapshot{
		revision: "new-cheat",
		url:      "https://example.com/new-cheat",
		sha256:   "def456",
		size:     7,
	}

	got, err := replaceSnapshots(manifest, tldr, cheat)
	if err != nil {
		t.Fatal(err)
	}
	out := string(got)
	for _, want := range []string{
		`Revision: "new-tldr"`,
		`URL:      "https://example.com/new-tldr"`,
		`SHA256:   "abc123"`,
		`Size:     42`,
		`Revision: "new-cheat"`,
		`SHA256:   "def456"`,
		`Size:     7`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("updated manifest does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "old-tldr") || strings.Contains(out, "old-cheat") {
		t.Errorf("updated manifest still contains an old pin:\n%s", out)
	}
}

func TestReplaceSnapshotsRequiresBothPins(t *testing.T) {
	manifest := []byte(`package manifest

var TldrSnapshot = Snapshot{
	Revision: "only-tldr",
}
`)
	if _, err := replaceSnapshots(manifest, snapshot{}, snapshot{}); err == nil {
		t.Fatal("replaceSnapshots() error = nil, want a missing-pin error")
	}
}
