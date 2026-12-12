package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestCoreOSRecipeTricksRank covers the CoreOS-native tools installed on the
// Fedora CoreOS host used for development. Queries describe the operation a
// reader wants, rather than repeating the command syntax.
func TestCoreOSRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"deployment json", "show the Fedora CoreOS deployment as json", "rpm-ostree status --json"},
		{"search layered packages", "search available packages on CoreOS", "rpm-ostree search"},
		{"remove layered package", "remove a layered package from CoreOS", "rpm-ostree uninstall"},
		{"rollback deployment", "roll back CoreOS and reboot", "rpm-ostree rollback --reboot"},
		{"rebase deployment", "rebase CoreOS to another refspec", "rpm-ostree rebase"},
		{"append kernel argument", "append a kernel argument to CoreOS", "rpm-ostree kargs"},
		{"ostree deployments", "list OSTree deployments on the host", "ostree admin status"},
		{"ostree cleanup", "clean unused OSTree deployments", "ostree admin cleanup"},
		{"ostree history", "show the OSTree commit history", "ostree log"},
		{"ostree remotes", "list configured OSTree remotes", "ostree remote list"},
		{"ostree integrity", "check an OSTree repository for corruption", "ostree fsck"},
		{"stream images", "list images in a Fedora CoreOS stream", "coreos-installer list-stream"},
		{"download image", "download a Fedora CoreOS image", "coreos-installer download"},
		{"install ignition", "install CoreOS with an Ignition file", "coreos-installer install"},
		{"toolbox create", "create a Toolbx development container", "toolbox create"},
		{"toolbox enter", "enter a Toolbx development container", "toolbox enter"},
		{"network state", "show network state as json with nmstate", "nmstatectl show"},
		{"network apply", "apply a persistent network state file with nmstate", "nmstatectl apply"},
		{"network validate", "validate an nmstate policy file", "nmstatectl validate"},
		{"bootc status", "show bootc host status as json", "bootc status"},
		{"bootc check", "check for a bootc image update", "bootc upgrade --check"},
		{"bootc switch", "switch bootc to another container image", "bootc switch"},
		{"bootc rollback", "apply the bootc rollback deployment", "bootc rollback --apply"},
		{"zincati update", "trigger an immediate Zincati update check", "zincati-update-now"},
		{"skopeo inspect", "inspect a container image in a registry", "skopeo inspect"},
		{"skopeo copy", "copy a container image between registries", "skopeo copy"},
		{"skopeo tags", "list tags in a container registry repository", "skopeo list-tags"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}
