package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestDistroSetupRecipeTricksRank covers one-liners harvested from the Fedora,
// openSUSE, and Debian setup notes. The distro name is part of each query so a
// machine that has several package managers installed can still pick the right
// entry.
func TestDistroSetupRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"enable rpmfusion on fedora", "rpmfusion-free-release"},
		{"enable the rpmfusion repositories on fedora", "rpmfusion-free-release"},
		{"replace fedora mesa drivers with the freeworld codecs", "mesa-va-drivers-freeworld"},
		{"install fedora multimedia codecs", "gstreamer1"},
		{"install a fedora package group", "dnf group install"},
		{"enable automatic fedora updates", "dnf5-automatic.timer"},
		{"restore selinux contexts in the home directory", "restorecon"},
		{"update all opensuse packages", "zypper dist-upgrade"},
		{"upgrade opensuse packages from packman", "--from packman"},
		{"install opensuse multimedia codecs", "libavcodec-full"},
		{"add an opensuse package repository", "zypper addrepo"},
		{"install a package with zypper", "zypper install {{package}}"},
		{"remove a package with zypper", "zypper remove {{package}}"},
		{"zypper search for an opensuse package", "zypper search"},
		{"add an apt signing key", "gpg --dearmor"},
		{"write an apt sources.list entry", "signed-by="},
		{"remove unused debian packages", "apt autoremove"},
		{"hold a debian package at its current version", "apt-mark hold"},
		{"install a local deb package", "apt install {{path}}"},
		{"mask sleep suspend and hibernation", "systemctl mask sleep.target"},
		{"enable the ssd trim timer", "fstrim.timer"},
		{"mask systemd oomd and enable earlyoom", "systemd-oomd"},
		{"set the console keyboard layout", "localectl set-keymap"},
		{"add the flathub repository", "flatpak remote-add"},
		{"install a package on fedora silverblue", "rpm-ostree install"},
		{"upgrade an immutable fedora system", "rpm-ostree upgrade"},
		{"create a distrobox container", "distrobox create"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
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
