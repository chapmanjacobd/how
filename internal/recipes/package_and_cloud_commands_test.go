package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestPackageAndCloudCommandsRank covers restricted Bash, terminal and
// encoding basics, package managers, archive and developer tools, Android and
// virtualization commands, cloud and security tools, media and desktop
// helpers, and specialist command-line products. Queries are written the way a
// reader would ask for the operation.
func TestPackageAndCloudCommandsRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		platform string
		shell    string
		display  string
		query    string
		want     string
	}{
		{"resume download fail http errors", "linux", "bash", "", "resume a download and fail on HTTP errors with curl", "curl --fail --remote-name --location --continue-at - {{url}}"},
		{"url safe base64 encode", "linux", "bash", "", "encode a file as URL-safe Base64 with basenc", "basenc --base64url {{path}}"},
		{"ring terminal bell", "linux", "bash", "", "ring the terminal bell", "tput bel"},
		{"flush routing rules", "linux", "bash", "", "delete all routing policy rules with ip", "ip rule flush"},
		{"btrfs progs version", "linux", "bash", "", "print the installed btrfs-progs version", "btrfs version"},
		{"restricted bash command", "linux", "bash", "", "run a command in a restricted bash shell", "rbash -c '{{command}}'"},
		{"restricted bash trace", "linux", "bash", "", "trace a restricted bash script", "rbash -x {{script}}"},
		{"restricted bash stop on error", "linux", "bash", "", "stop a restricted bash script at the first error", "rbash -e {{script}}"},

		{"pacman hold package upgrade", "linux", "bash", "", "upgrade the system with pacman while holding one package back", "pacman --sync --refresh --sysupgrade --ignore {{package}}"},
		{"pacman foreign packages", "linux", "bash", "", "pacman query foreign packages", "pacman --query --foreign"},
		{"pacman available upgrades", "linux", "bash", "", "list installed packages with newer versions available using pacman", "pacman --query --upgrades"},
		{"pacman removal dry run", "linux", "bash", "", "dry run a pacman package removal with --print", "pacman --remove --print {{package}}"},
		{"pacman file owner regex", "linux", "bash", "", "find the pacman package that owns a file matching a regex", "pacman --files --regex '{{pattern}}'"},
		{"pacman package files", "linux", "bash", "", "list the files owned by a pacman package as absolute paths", "pacman --query --list --quiet {{package}}"},
		{"pacman dependency check", "linux", "bash", "", "check local pacman dependency consistency and print only errors", "pacman --database --check --quiet"},
		{"nix upgrade installation", "linux", "bash", "", "upgrade the nix installation to the latest stable release", "nix upgrade-nix"},
		{"nala remove stale packages", "linux", "bash", "", "remove partially downloaded deb files that can no longer be fetched with nala", "nala autoclean"},
		{"aura downgrade cached package", "linux", "bash", "", "downgrade an arch package using the local package cache with aura", "aura --downgrade {{package}}"},
		{"batch queue script", "linux", "bash", "", "queue a script to run when system load permits with batch", "batch -f {{script}}"},

		{"7z supported formats", "linux", "bash", "", "list the archive formats supported by 7-Zip", "7z i"},
		{"lrzuntar extract archive", "linux", "bash", "", "extract a tar.lrz archive into the current directory with lrzuntar", "lrzuntar {{archive}}"},
		{"lrzuntar threads", "linux", "bash", "", "extract a tar.lrz archive with lrzuntar using a specific number of processor threads", "lrzuntar -p {{threads}} {{archive}}"},
		{"lrunzip decompress", "linux", "bash", "", "decompress an lrzip file in place", "lrunzip {{archive}}"},
		{"lrunzip output path", "linux", "bash", "", "decompress an lrzip file to a chosen output path with lrunzip", "lrunzip -o {{output}} {{archive}}"},
		{"rmlint duplicate extension", "linux", "bash", "", "find duplicate files that share an extension with rmlint", "rmlint --match-extension {{path}}"},

		{"cargo build threads", "linux", "bash", "", "build a rust project with a specific number of threads using cargo", "cargo build --jobs {{threads}}"},
		{"cargo doc offline", "linux", "bash", "", "build rust documentation without accessing the network", "cargo doc --offline"},
		{"poetry development dependency", "linux", "bash", "", "add a development dependency with poetry add --group dev", "poetry add --group dev {{dependency}}"},
		{"bats filter tags", "linux", "bash", "", "run only the bats tests carrying given tags", "bats --filter-tags {{tags}} {{tests}}"},
		{"bats failure output", "linux", "bash", "", "print the output of failed bats tests", "bats --print-output-on-failure {{tests}}"},
		{"checkmake makefiles", "linux", "bash", "", "check one or more makefiles for common problems with checkmake", "checkmake {{makefiles}}"},
		{"checkmake list rules", "linux", "bash", "", "list the rules that checkmake can run", "checkmake --list-rules"},
		{"commitlint last message", "linux", "bash", "", "lint the last commit message with commitlint", "commitlint --edit"},
		{"commitlint stdin", "linux", "bash", "", "pipe a commit message into commitlint on stdin", "echo '{{message}}' | commitlint"},
		{"swift xcode project", "osx", "zsh", "", "generate an xcode project for a swift package", "swift package generate-xcodeproj"},
		{"exercism workspace path", "linux", "bash", "", "print the path to the exercism solution workspace", "exercism workspace"},

		{"adb dump properties", "linux", "bash", "", "dump all android system properties from a device or emulator", "adb shell getprop"},
		{"adb reset permissions", "linux", "bash", "", "reset all runtime permissions on an android device", "adb shell pm reset-permissions"},
		{"adb key event", "linux", "bash", "", "send a key event to an android device", "adb shell input keyevent {{keycode}}"},
		{"android package path", "android", "posix", "", "print the apk path for an android package", "pm path {{package}}"},
		{"scrcpy fullscreen", "linux", "bash", "", "mirror an android device in fullscreen mode", "scrcpy --fullscreen"},
		{"virsh delete machine", "linux", "bash", "", "delete a running virtual machine and its definition", "virsh destroy {{guest}} && virsh undefine {{guest}}"},

		{"cloudflare tunnel local service", "linux", "bash", "", "expose a local service through a cloudflare tunnel", "cloudflared tunnel --hostname {{hostname}} localhost:{{port}}"},
		{"syncthing device id", "linux", "bash", "", "print the syncthing device id", "syncthing -device-id"},
		{"syncthing reset index", "linux", "bash", "", "force a full syncthing index exchange", "syncthing -reset-deltas"},
		{"syncthing paths", "linux", "bash", "", "show the configuration and database paths used by syncthing", "syncthing -paths"},
		{"syncthing monitor process", "linux", "bash", "", "disable the syncthing monitor process", "syncthing -no-restart"},
		{"pihole system status", "linux", "bash", "", "show detailed pi-hole system status", "pihole chronometer"},
		{"pihole restart dns", "linux", "bash", "", "restart the pi-hole dns daemon without restarting the server", "pihole restartdns"},
		{"ffuf recursive discovery", "linux", "bash", "", "discover directories recursively with a per-job time limit using ffuf", "ffuf -w {{wordlist}} -u {{url}}/FUZZ -maxtime-job 60 -recursion -recursion-depth 2"},
		{"amass database enumerations", "linux", "bash", "", "list the enumerations stored in an amass database", "amass db -dir {{database}} -list"},
		{"amass d3 graph", "linux", "bash", "", "generate a d3.js graph from amass data", "amass viz -d3 -dir {{database}}"},
		{"amass dot graph", "linux", "bash", "", "generate a graphviz dot file from amass data", "amass viz -dot -dir {{database}}"},
		{"amass gexf graph", "linux", "bash", "", "generate a gexf graph from amass data", "amass viz -gexf -dir {{database}}"},
		{"semanage dontaudit rules", "linux", "bash", "", "enable or disable dontaudit rules in a selinux policy store", "semanage dontaudit -S {{store}} {{on|off}}"},
		{"registry key flags", "windows", "cmd", "", "show the flags for a windows registry key", "reg flags {{key}} query"},
		{"registry set flags", "windows", "cmd", "", "set flags for a registry key and unset unmentioned flags", "reg flags {{key}} set {{flags}}"},
		{"registry flags subkeys", "windows", "cmd", "", "set flags for a registry key and its subkeys", "reg flags {{key}} set {{flags}} /s"},

		{"feh slideshow once", "linux", "bash", "x11", "show an image slideshow once and exit with feh", "feh --cycle-once {{images}}"},
		{"asciinema record session", "linux", "bash", "", "record a terminal session with asciinema", "asciinema rec"},
		{"musescore audio driver", "linux", "bash", "", "start musescore with a specific audio driver", "musescore --audio-driver {{driver}}"},

		{"timew running stopwatches", "linux", "bash", "", "show the running timewarrior stopwatches", "timew"},
		{"timew stop by tag", "linux", "bash", "", "stop the timewarrior stopwatch with a given tag", "timew stop {{tag}}"},
		{"hledger food cash pipeline", "linux", "bash", "", "compute the cash spent on food from a hledger journal pipeline", "hledger print assets:cash | hledger -f- -I balance expenses:food --depth 2"},
		{"powershell execution policy", "linux", "powershell", "", "set the powershell execution policy for the current session", "pwsh -ExecutionPolicy {{policy}}"},
		{"pipewire playback targets", "linux", "bash", "", "list available pipewire playback targets", "pw-cat --playback --list-targets"},
		{"pipewire recording targets", "linux", "bash", "", "list available pipewire recording targets", "pw-cat --record --list-targets"},

		{"genid uuid v4", "linux", "bash", "", "generate a uuidv4 with genid", "genid uuid"},
		{"genid uuid v5", "linux", "bash", "", "generate a uuidv5 from a namespace and name", "genid uuidv5 {{namespace}} {{name}}"},
		{"genid discord snowflake", "linux", "bash", "", "generate a discord snowflake with genid --script without a trailing newline", "genid --script snowflake"},
		{"genid anonymous id", "linux", "bash", "", "generate a generic anonymous id from a real id with genid", "genid gaid {{real_id}}"},
		{"rc listen tcp port", "linux", "bash", "", "listen on a tcp port with rc", "rc -lp {{port}}"},
		{"rc reverse shell", "linux", "bash", "", "start a reverse shell against a host with rc", "rc {{host}} {{port}} -r {{shell}}"},
		{"apx initialize container", "linux", "bash", "", "initialize an apx container", "apx init"},
		{"apx install packages", "linux", "bash", "", "install packages inside an apx container", "apx install {{packages}}"},
		{"apx refresh package list", "linux", "bash", "", "refresh the package list inside an apx container", "apx update"},
		{"apx container shell", "linux", "bash", "", "enter an apx container shell", "apx enter"},
		{"abroot transactional shell", "linux", "bash", "", "enter a transactional shell in the future root partition", "abroot shell"},
		{"abroot future root command", "linux", "bash", "", "run one command in the future root partition and switch on next boot", "abroot exec '{{command}}'"},
		{"protonvpn fastest server", "linux", "bash", "", "connect to the fastest protonvpn server", "protonvpn-cli connect --fastest"},
		{"protonvpn random protocol", "linux", "bash", "", "connect to a random protonvpn server over a chosen protocol", "protonvpn-cli connect --random --protocol {{udp|tcp}}"},
		{"protonvpn netshield malware", "linux", "bash", "", "block malware through protonvpn netshield", "protonvpn-cli netshield --malware"},
		{"protonvpn kill switch", "linux", "bash", "", "enable the protonvpn kill switch", "protonvpn-cli killswitch --on"},
		{"spatial worker build", "linux", "bash", "", "build spatialos workers for a project", "spatial worker build"},
		{"spatial local deployment", "linux", "bash", "", "start a local spatialos deployment from a launch configuration", "spatial local launch {{config}} --snapshot={{snapshot}}"},
		{"spatial cloud assembly", "linux", "bash", "", "upload a spatialos assembly for cloud deployment", "spatial cloud upload {{assembly}}"},
		{"ohdear add site", "linux", "bash", "", "add a site to oh dear", "ohdear-cli sites:add {{url}}"},
		{"ohdear list sites", "linux", "bash", "", "list oh dear sites and their status", "ohdear-cli sites:list"},
		{"ohdear show site", "linux", "bash", "", "show details for one oh dear site", "ohdear-cli sites:show {{id}}"},
		{"forkrun parallel lines", "linux", "bash", "", "run a command in parallel for each line on stdin with forkrun", "forkrun {{command}}"},
		{"forkrun null records", "linux", "bash", "", "run a command for each null separated stdin record with forkrun -z", "forkrun -z {{command}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell).WithDisplayServer(tt.display)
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
