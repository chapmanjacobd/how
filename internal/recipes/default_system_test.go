package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestDefaultSystemRecipeTricksRank covers the commands harvested from the
// default-system plan. Queries are written the way a reader would ask for the
// operation, not as the recipe description. The retained entries use only
// programs in Fedora's base groups, shell builtins, or the desktop stack.
//
// Ten plan entries are not repeated because an existing recipe already covers
// them: the option-order duplicates pgrep -af and du -sh, the fish-specific
// chsh form, the sudo-prefixed hostnamectl, loginctl, systemctl mask, and fdisk
// forms, and curl --head, dnf group install, and usermod -aG.
func TestDefaultSystemRecipeTricksRank(t *testing.T) {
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
		{"append while showing", "append standard input to a file with tee", "tee -a {{path}}"},
		{"mime and charset", "show the mime type and charset of a file briefly", "file -bi {{path}}"},
		{"locate no database update", "find paths without updating the locate database", "locate -N -i {{pattern}}"},
		{"sudo edit", "edit a root owned file without running the editor as root", "sudoedit {{path}}"},
		{"quiet recursive zip", "zip a folder quietly and recursively", "zip -qr {{archive}} {{path}}"},
		{"align tsv", "align tsv fields into padded columns", "column -t -s $'\\t'"},
		{"less without clearing", "page a file with less and keep raw colors", "less -FSRXc {{path}}"},
		{"sizes descending", "sort human readable sizes from largest to smallest", "sort -r -h {{path}}"},
		{"reflink copy", "copy a directory with copy on write when possible", "cp --reflink=auto -r {{source}} {{destination}}"},
		{"real filesystems", "show real filesystems with types hiding virtual ones", "df -x tmpfs -x efivarfs -x devtmpfs -Th"},
		{"interrupt with status", "stop a command after a duration with timeout", "timeout --preserve-status --signal INT {{duration}} {{command}}"},
		{"iec sizes from stdin", "format byte counts from stdin as iec sizes", "numfmt --to=iec"},
		{"unique ignoring case", "sort a file and deduplicate its lines", "sort --unique --ignore-case {{path}}"},
		{"show tabs", "show tabs and line endings in a file", "cat -A {{path}}"},
		{"split by size", "split a file into fifty megabyte parts with numeric suffixes", "split -d -C 50MB {{file}} {{prefix}}"},
		{"iso minutes", "print an iso timestamp with minutes", "date -Iminutes"},
		{"copy with progress", "copy a device or file with progress output", "dd status=progress if={{source}} of={{destination}}"},
		{"rsync overall progress", "copy files with one overall progress line and update only newer files", "rsync -auh --info=progress2 --no-inc-recursive {{source}} {{destination}}"},
		{"process elapsed state", "show elapsed time and process state for a pid", "ps -o pid,etime,stat,command -p {{pid}}"},
		{"rsync move", "move files with rsync and show progress", "rsync -ah --info=progress2 --no-inc-recursive --remove-source-files {{source}} {{destination}}"},
		{"rsync partial resume", "resume an interrupted rsync copy from a partial directory", "rsync -ah --info=progress2 --no-inc-recursive --partial-dir=.rsync-partial {{source}} {{destination}}"},
		{"flatten files", "flatten files from subdirectories into the current directory", "find {{path}} -mindepth 2 -type f -exec mv --backup=numbered -t \"$(pwd)\" {} +"},
		{"timestamps with files", "list files with sortable modification timestamps", "find {{path}} -type f -printf '%TY-%Tm-%Td %TT %p\\n'"},
		{"delete broken links", "delete broken symbolic links under a tree", "find {{path}} -xtype l -delete"},
		{"exclusive lock", "run a command under a non blocking exclusive lock", "flock -n -E 75 {{lockfile}} {{command}}"},
		{"pause and resume", "pause a process and then resume it", "kill -STOP {{pid}}; kill -CONT {{pid}}"},
		{"descriptor summary", "summarize open file descriptors by type with lsfd", "lsfd --summary"},
		{"port with full names", "list full command names listening on a local port", "lsof +c 0 -i :{{port}}"},
		{"pids using file", "print only the pids that have a file open", "lsof -n -t {{path}}"},
		{"child commands", "show the command lines of a process's children", "ps -o command= --ppid {{pid}}"},
		{"matching resource use", "show memory and cpu use for processes matching a name", "ps -o etime,state,%mem,%cpu -p $(pgrep {{pattern}})"},
		{"parent pid only", "print only the parent pid of a process", "ps -o ppid --no-headers {{pid}}"},
		{"wait channel", "show the kernel wait channel of processes", "ps -weo pid,stat,wchan:20,args"},
		{"one tar member", "print one file from a tar archive to stdout", "tar -xf {{archive}} {{entry}} -O"},
		{"zstd filter tar", "create a zstd compressed tar using the zstd filter", "tar cf {{archive}}.tzst -I zstd {{path}}"},
		{"max xz stdin", "compress stdin with the maximum xz preset", "xz -cze7 > {{archive}}.xz"},
		{"zstd to stdout", "print a zst file to stdout with zstdcat", "zstdcat {{archive}}"},
		{"remote sudo rsync", "copy files as root on a remote host with rsync", "rsync -ah --info=progress2 --no-inc-recursive --rsync-path='sudo rsync' {{source}} {{destination}}"},
		{"rsync files list", "move only the paths listed in a file with rsync", "rsync -a --remove-source-files --files-from={{list}} {{source}} {{destination}}"},
		{"user timers all", "list all user systemd timers without a pager", "systemctl --user list-timers --all --no-pager"},
		{"journal since", "show journal logs since a given time", "journalctl --since '{{time}}'"},
		{"decoded kernel logs", "show decoded kernel log messages with facility names", "dmesg --human --nopager --decode"},
		{"add repo file", "add a dnf repository from a repo file", "sudo dnf config-manager addrepo -y --from-repofile={{url}}"},
		{"swap packages", "swap one installed dnf package for a replacement", "sudo dnf swap {{old_package}} {{new_package}}"},
		{"trust tailscale", "trust the tailscale interface in firewalld", "firewall-cmd --permanent --zone=trusted --add-interface=tailscale0"},
		{"journal without hostname", "show recent journal lines and hide the hostname with journalctl", "journalctl --no-hostname -n12000 -a"},
		{"user unit at end", "open the user journal at the end for one unit", "journalctl --user -n5000 --pager-end -u {{unit}}"},
		{"vacuum ten days", "delete journal entries older than ten days", "journalctl --vacuum-time=10d"},
		{"import rpm key", "import an rpm signing key", "rpm --import {{url}}"},
		{"rpm all details", "show details for all installed rpm packages", "rpm -qia"},
		{"enable user timer", "enable and start a user timer now", "systemctl --user enable --now {{unit}}.timer"},
		{"user main pid", "show the main pid of a user service", "systemctl --user show -p MainPID {{unit}}"},
		{"no swap scope", "start a transient user scope with swap disabled", "systemd-run --user --scope -p MemorySwapMax=0M {{command}}"},
		{"memory limit wait", "run a command with a 4g memory limit and stream its output", "systemd-run --user --wait --pipe --collect --same-dir -p MemoryMax=4G -- {{command}}"},
		{"package details", "show dnf package version repository and size", "sudo dnf info {{package}}"},
		{"enable copr", "enable a fedora copr repository", "sudo dnf copr enable {{owner/project}}"},
		{"download upgrade", "download a fedora release upgrade for an offline upgrade", "sudo dnf system-upgrade download --releasever={{version}}"},
		{"package files", "list the files owned by an installed package with rpmquery", "rpmquery -ql {{package}}"},
		{"transaction details", "show the packages in a dnf transaction", "sudo dnf history info {{id}}"},
		{"btrfs balance usage", "start a btrfs balance with dusage", "btrfs filesystem balance start -dusage={{percent}} {{mountpoint}}"},
		{"btrfs path size", "show btrfs exclusive and shared size for a path", "btrfs filesystem du -s {{path}}"},
		{"btrfs compression", "show btrfs compression ratios for a path", "compsize {{path}}"},
		{"block device details", "list block devices with hctl mountpoint and uuid columns", "lsblk -o HCTL,NAME,SIZE,FSTYPE,MOUNTPOINT,UUID"},
		{"trim filesystem", "discard unused blocks on an ssd with fstrim", "fstrim -v {{mountpoint}}"},
		{"ext4 large files", "format ext4 for large files with no reserved blocks", "mkfs.ext4 -T largefile -m 0 -e continue {{device}}"},
		{"image sectors json", "print free sectors in a disk image as json", "parted --script {{image}} unit b print free --json"},
		{"udisks mount", "mount a device as the desktop user with udisks", "udisksctl mount -b {{device}}"},
		{"erase signatures", "erase all filesystem signatures from a device", "wipefs -a {{device}}"},
		{"read only snapshot", "create a read only btrfs snapshot", "btrfs subvolume snapshot -r {{source}} {{destination}}"},
		{"scrub status", "show btrfs scrub status and errors", "btrfs scrub status {{mountpoint}}"},
		{"metadata only send", "send only btrfs metadata changes incrementally", "btrfs send --no-data -p {{parent}} {{subvolume}}"},
		{"btrfs allocation", "show btrfs data and metadata allocation", "btrfs filesystem usage {{mountpoint}}"},
		{"start scrub", "start a btrfs scrub to verify checksums", "btrfs scrub start {{device}}"},
		{"delete snapshots each", "delete btrfs snapshots committing after each one", "btrfs subvolume delete --commit-each {{path}}"},
		{"defragment btrfs", "defragment a btrfs directory recursively", "btrfs filesystem defragment -r {{path}}"},
		{"balance running", "show whether a btrfs balance is running", "btrfs balance status {{mountpoint}}"},
		{"device errors", "show btrfs read write and checksum error counts", "btrfs device stats {{mountpoint}}"},
		{"sct timeout", "set the sct error recovery timeout to seven seconds", "smartctl -l scterc,70,70 {{device}}"},
		{"dump superblock", "dump a btrfs superblock for recovery", "btrfs inspect-internal dump-super {{device}}"},
		{"find root tree", "find btrfs root tree generations", "btrfs-find-root {{device}}"},
		{"partition table", "print a partition table without the interactive prompt", "parted --script {{device}} print"},
		{"smart attributes", "show raw smart attributes for a drive", "smartctl -A {{device}}"},
		{"zoned zones", "report zoned block device zone information", "blkzone report {{device}}"},
		{"mirror without tags", "mirror a website but skip tag archive pages", "wget --force-directories -np -r -l inf --reject-regex '/tag/|/tags/|\\?tag' --continue {{url}}"},
		{"connect wifi prompt", "connect to a wifi network interactively", "nmcli -a device wifi connect '{{ssid}}'"},
		{"follow redirects", "follow redirects and print the body with curl", "curl -L {{url}}"},
		{"ed25519 key", "create an ed25519 ssh key without a passphrase", "ssh-keygen -t ed25519 -C '{{comment}}' -f {{path}} -q -N ''"},
		{"watch neighbours", "watch ipv4 neighbour table changes", "ip -4 monitor neigh"},
		{"interface up", "bring a network interface up with ip", "ip link set dev {{interface}} up"},
		{"wifi rescan", "rescan for wifi networks", "nmcli -d wifi rescan"},
		{"connection dns", "set manual dns servers on a networkmanager connection", "nmcli con mod '{{connection}}' ipv4.dns '1.1.1.1 8.8.8.8'"},
		{"ignore dhcp dns", "ignore dns servers provided by dhcp", "nmcli con mod '{{connection}}' ipv4.ignore-auto-dns yes"},
		{"connection up", "bring a saved networkmanager connection up", "nmcli con up '{{connection}}'"},
		{"network counters", "show all network stack counters including zeros", "nstat -az"},
		{"compressed transfer size", "measure the compressed transfer size of a url", "curl -H 'Accept-Encoding: gzip' -so /dev/null {{url}} -w '%{size_download} bytes\\n'"},
		{"url size and time", "measure a url's size and total response time", "curl -sS -o /dev/null -L --max-time {{duration}} -w '%{size_download} %{time_total}\\n' {{url}}"},
		{"ssh reachable", "test if an ssh host is reachable without prompting", "ssh -o BatchMode=yes -o ConnectTimeout=5 {{host}} exit"},
		{"validate sshd", "validate the ssh server configuration without restarting", "sshd -t"},
		{"quiet download", "download a url quietly to a named file", "wget --no-verbose -O {{path}} {{url}}"},
		{"byte range", "download part of a file with a byte range", "curl -s -r {{range}} {{url}}"},
		{"custom header", "send a request with a custom http header", "curl -s -H '{{header}}' {{url}}"},
		{"atomic part download", "download a file to a part file and retry failures", "curl -fsSL --retry 3 --connect-timeout 15 -o '{{destination}}.part' {{url}}"},
		{"tcp sockets", "list tcp sockets", "ss -t"},
		{"ssh x11", "run a remote gui program with ssh x11 forwarding", "ssh -X {{host}}"},
		{"ftp upload", "upload to ftp without globbing and skip certificate checks", "curl -T {{path}} ftp://{{host}} --globoff -k"},
		{"public ipv4", "look up my public ipv4 address with opendns", "dig -4 +short myip.opendns.com @resolver1.opendns.com"},
		{"close ssh master", "close the ssh multiplexing master for a host", "ssh -O exit {{host}}"},
		{"large console font", "load a large console font", "setfont ter-132n.psf.gz"},
		{"scancode keycode", "map a keyboard scancode to a keycode", "setkeycodes 6e 97"},
		{"delete dangling", "remove dangling symlinks with symlinks", "symlinks -r -d {{path}}"},
		{"show console glyphs", "show the glyphs in the current console font", "showconsolefont"},
		{"tab stops", "print the terminal tab stops", "tabs"},
		{"nfs exports", "show the exported nfs filesystems and options", "exportfs -v"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
