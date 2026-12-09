package search

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

func TestRecipesRankPlainFileAndRepositoryRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	tests := []struct {
		query string
		want  string
	}{
		{"delete a file", "rm {{path}}"},
		{"delete a directory", "rm -r {{path}}"},
		{"list files in a directory", "ls {{path}}"},
		{"init a git repo", "git init {{path}}"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if results[0].Entry.Command != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestRecipesHandleLazyRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash").WithDisplayServer("x11")

	tests := []struct {
		query string
		want  string
	}{
		{"big files", "find {{path}} -type f -printf '%s %p\\n' | sort -nr | head -n 20"},
		{"disk space", "df -h"},
		{"kill port", "fuser -k"},
		{"public ip", "curl -s https://ifconfig.me"},
		{"youtube mp3", "yt-dlp -x --audio-format mp3"},
		{"pdf text", "pdftotext"},
		{"screen record", "ffmpeg -f x11grab"},
		{"json pretty", "jq ."},
		{"find empty", "find {{path}} -type f -empty"},
		{"untar", "tar xf"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestRecipesRankCommonRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux").WithDisplayServer("x11")

	tests := []struct {
		query string
		want  string
	}{
		{"find files larger than 100mb", "find {{path}} -type f -size +{{size}}"},
		{"list files modified in the last 7 days", "find {{path}} -type f -mtime -{{days}}"},
		{"show disk usage sorted by size", "du -h --max-depth=1 {{path}} | sort -hr"},
		{"follow a log file", "tail -f {{path}}"},
		{"search text in a folder", "grep -rn -- {{pattern}} {{path}}"},
		{"replace a string in all files recursively", "grep -rl -- {{old}} {{path}}"},
		{"replace foo with bar in ./src", "grep -rl -- {{old}} {{path}}"},
		{"download https://example.com/file.zip to file.zip", "curl"},
		{"search for TODO in ./src", "grep -rn --"},
		{"list open ports", "ss -tulpn"},
		{"find the process using port 8080", "lsof -i :{{port}}"},
		{"make a file executable", "chmod +x {{path}}"},
		{"record the screen", "ffmpeg -f x11grab"},
		{"compress an image", "magick {{path}} -quality 80"},
		{"convert png to jpg", "magick {{path}} {{destination}}"},
		{"rename all jpg files to png", "for f in *.{{old_ext}}"},
		{"show the public ip address", "curl -s https://ifconfig.me"},
		{"show current weather", "wttr.in"},
		{"search commit messages for a word", "git log --oneline --grep={{pattern}}"},
		{"undo the last git commit but keep changes", "git reset --soft HEAD~1"},
		{"list container names", "docker ps --format"},
		{"list all container hostnames", "docker inspect"},
		{"compress a pdf", "gs -sDEVICE=pdfwrite"},
		{"generate a random password", "openssl rand"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if !strings.Contains(results[0].Entry.Command, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestRecipesRankAdditionalRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	tests := []struct {
		query string
		want  string
	}{
		{"show a directory tree", "tree -L 2"},
		{"find directories by name", "-type d -name"},
		{"find files by name ignoring case", "-iname"},
		{"find empty files", "find {{path}} -type f -empty"},
		{"find broken symbolic links", "-xtype l"},
		{"count files in a directory", "find {{path}} -type f | wc -l"},
		{"list files with details", "ls -lah"},
		{"kill the process on port 8080", "fuser -k"},
		{"make a file private", "chmod 600"},
		{"change the owner of a directory recursively", "chown -R"},
		{"find world-writable files", "-perm -o+w"},
		{"show file size in bytes", "stat -c '%s %n'"},
		{"create a tar.zst archive", "tar --zstd -cf"},
		{"extract a tar.zst archive", "tar --zstd -xf"},
		{"create a password protected zip", "zip -er"},
		{"split a file into 100mb parts", "split -b 100M"},
		{"join split file parts", "cat {{path}}*"},
		{"compress a file with zstd", "zstd -T0"},
		{"decompress a zstd file", "unzstd"},
		{"list all git branches", "git branch -a"},
		{"rename the current git branch", "git branch -m"},
		{"unstage a file", "git restore --staged"},
		{"preview untracked files", "git clean -nd"},
		{"delete untracked files", "git clean -fd"},
		{"show the changes in a commit", "git show"},
		{"fetch all remotes and prune", "git fetch --all --prune"},
		{"git pull with rebase", "git pull --rebase"},
		{"change the git remote url", "git remote set-url"},
		{"show git history for all branches", "git log --oneline --graph --all"},
		{"build a docker image", "docker build -t"},
		{"run a temporary docker container", "docker run --rm -it"},
		{"stop all docker containers", "docker stop $(docker ps -q)"},
		{"remove unused docker images", "docker image prune -a"},
		{"show docker container resource usage", "docker stats"},
		{"inspect a docker container", "docker inspect"},
		{"show the last hour of docker logs", "docker logs --since 1h"},
		{"restart docker compose services", "docker compose restart"},
		{"pull a docker image", "docker pull"},
		{"remove a docker container", "docker rm"},
		{"remove a docker image", "docker rmi"},
		{"restart a docker container", "docker restart"},
		{"show processes in a docker container", "docker top"},
		{"docker port for a container", "docker port"},
		{"start a systemd service", "systemctl start"},
		{"stop a systemd service", "systemctl stop"},
		{"enable a service at boot", "systemctl enable"},
		{"disable a service at boot", "systemctl disable"},
		{"list failed systemd services", "list-units --failed"},
		{"follow the logs of a service", "journalctl -u"},
		{"show journal errors since boot", "journalctl -p err -b"},
		{"reload systemd unit files", "daemon-reload"},
		{"list disks with filesystem types", "lsblk -f"},
		{"show disk smart health", "smartctl -a"},
		{"show swap usage", "swapon --show"},
		{"list allowed sudo commands", "sudo -l"},
		{"add a user to a group", "usermod -aG"},
		{"delete a user and their home directory", "userdel -r"},
		{"show recent logins", "last -n 20"},
		{"list nearby wifi networks", "nmcli device wifi list"},
		{"forward a remote port to localhost", "ssh -L"},
		{"create a socks proxy over ssh", "ssh -D"},
		{"copy a directory to a remote host", "scp -r"},
		{"listen on a port with netcat", "nc -l"},
		{"follow redirects and show headers", "curl -IL"},
		{"check if a url is reachable", "wget --spider"},
		{"mirror a website for offline viewing", "wget -r -np -k"},
		{"mirror a directory and delete extra files", "rsync -av --delete"},
		{"convert a video to mp3", "libmp3lame"},
		{"compress a video", "ffmpeg -i {{path}} -c:v libx264 -crf 28"},
		{"resize a video to 1080p", "scale=-2:1080"},
		{"extract a frame from a video", "ffmpeg -ss 00:00:05"},
		{"extract one frame per second", "fps=1"},
		{"remove audio from a video", "-an -c:v copy"},
		{"rotate a video 90 degrees", "transpose=1"},
		{"join video files", "ffmpeg -f concat"},
		{"burn subtitles into a video", "subtitles="},
		{"show video duration", "format=duration"},
		{"show video resolution", "stream=width,height"},
		{"check audio codec", "stream=codec_name"},
		{"strip metadata from an image", "magick {{path}} -strip"},
		{"create an image thumbnail", "magick {{path}} -thumbnail"},
		{"rotate an image 90 degrees", "magick {{path}} -rotate 90"},
		{"convert an image to grayscale", "-colorspace Gray"},
		{"add a watermark to an image", "-annotate"},
		{"create a gif from images", "magick -delay"},
		{"remove all exif metadata", "exiftool -all="},
		{"rename photos by date taken", "exiftool '-filename<DateTimeOriginal'"},
		{"extract text from a pdf", "pdftotext"},
		{"convert markdown to pdf", "pandoc {{path}} -o"},
		{"download a video", "yt-dlp {{url}}"},
		{"download audio from a video", "yt-dlp -x --audio-format mp3"},
		{"start a local web server", "python -m http.server"},
		{"serve a directory on the network", "--bind 0.0.0.0"},
		{"save python packages to requirements", "pip freeze"},
		{"install python packages from requirements", "pip install -r requirements.txt"},
		{"rerun failed tests", "pytest --lf"},
		{"stop tests at first failure", "pytest -x"},
		{"start the npm dev server", "npm run dev"},
		{"run npm tests", "npm test"},
		{"build npm project for production", "npm run build"},
		{"run rust tests", "cargo test"},
		{"run a rust project", "cargo run"},
		{"check go source", "go vet"},
		{"run go tests with coverage", "go test -cover"},
		{"list json keys", "jq 'keys'"},
		{"count json elements", "jq 'length'"},
		{"print json array items", "jq -r '.[]'"},
		{"convert json to yaml", "yq -P"},
		{"convert yaml to json", "yq -o=json"},
		{"display csv as a table", "column -s, -t"},
		{"add a prefix to every line", "sed 's/^/"},
		{"add a suffix to every line", "sed 's/$/"},
		{"remove trailing whitespace", "[[:space:]]*$"},
		{"base64 encode a string", "| base64"},
		{"base64 decode a string", "| base64 -d"},
		{"search shell history", "history | grep"},
		{"convert unix timestamp to date", "date -d @"},
		{"generate a random number", "shuf -i 1-100"},
		{"flip a coin", "shuf -e heads tails"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if !strings.Contains(results[0].Entry.Command, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestRecipesRankCommonShellCommands(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	tests := []struct {
		query string
		want  string
	}{
		{"go up two directories", "cd ../.."},
		{"change to a directory and list files", "cd {{path}} && ls"},
		{"print a line of text", "echo '{{text}}'"},
		{"append text to a file", ">> {{path}}"},
		{"check if a file exists", "test -e"},
		{"run a command after logout", "nohup"},
		{"kill a command after 30 seconds", "timeout {{count}}s"},
		{"run a command with low priority", "nice -n 10"},
		{"run a command on every file", "xargs -0 {{command}}"},
		{"delete files found by find", "xargs -0 rm"},
		{"run commands in parallel over files", "xargs -0 -P"},
		{"save command output and show it", "| tee {{path}}"},
		{"append command output to a file", "| tee -a"},
		{"write to a file with sudo", "sudo tee"},
		{"create a bootable usb from iso", "dd if={{path}}"},
		{"clone a disk", "bs=4M status=progress conv=fsync"},
		{"create a file with random bytes", "/dev/urandom"},
		{"automatically answer yes", "yes |"},
		{"view a file with line numbers", "less -N"},
		{"follow a file as it grows", "less +F"},
		{"split a file at a pattern", "csplit"},
		{"show a file as octal bytes", "od -c"},
		{"change group ownership recursively", "chgrp -R"},
		{"set a restrictive default file mask", "umask 077"},
		{"copy a file and set permissions", "install -m"},
		{"securely delete a file", "shred -u"},
		{"create a large empty file", "fallocate -l"},
		{"create a gpt partition table", "mklabel gpt"},
		{"enable a network interface", "ifconfig {{interface}} up"},
		{"start a service with an init script", "service {{service}} start"},
		{"run a command at a specific time", "| at {{time}}"},
		{"write a message to the system log", "logger"},
		{"hide the terminal cursor", "tput civis"},
		{"install a package with dnf", "dnf install"},
		{"install a snap package", "snap install"},
		{"list kubernetes pods", "kubectl get pods"},
		{"list podman containers", "podman ps -a"},
		{"decrypt an age file", "age -d"},
		{"show virtual memory statistics", "vmstat 1"},
		{"show hardware information from bios", "dmidecode -t system"},
		{"show the arp cache", "arp -n"},
		{"extract an archive with cpio", "cpio -idmv"},
		{"forward a local port with socat", "socat TCP-LISTEN"},
		{"search manual pages for a keyword", "man -k"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if !strings.Contains(results[0].Entry.Command, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestRecipesRotateImageLeftAndRight(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux").WithDisplayServer("x11")

	tests := []struct {
		query string
		want  string
	}{
		{"rotate image left", "magick {{path}} -rotate -90 {{destination}}"},
		{"rotate image right", "magick {{path}} -rotate 90 {{destination}}"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if results[0].Entry.Command != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestRecipesFilterDisplayServerCommands(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		displayServer string
		platform      string
		shell         string
		query         string
		want          string
	}{
		{"x11", "linux", "bash", "record the screen", "ffmpeg -f x11grab"},
		{"wayland", "linux", "bash", "record the screen", "wf-recorder -f {{destination}}"},
		{"x11", "linux", "bash", "copy to the clipboard", "xclip -selection clipboard < {{path}}"},
		{"wayland", "linux", "bash", "copy to the clipboard", "wl-copy < {{path}}"},
		{"windows", "windows", "cmd", "record the screen", "ffmpeg -f gdigrab"},
		{"windows", "windows", "cmd", "copy to the clipboard", "clip < {{path}}"},
		{"windows", "windows", "powershell", "copy to the clipboard", "Set-Clipboard"},
		{"windows", "windows", "powershell", "paste the clipboard to a file", "Get-Clipboard > {{destination}}"},
		{"macos", "osx", "zsh", "record the screen", "screencapture -v {{destination}}"},
		{"macos", "osx", "zsh", "copy to the clipboard", "pbcopy < {{path}}"},
		{"macos", "osx", "zsh", "paste the clipboard to a file", "pbpaste > {{destination}}"},
	}
	for _, tt := range tests {
		t.Run(tt.displayServer+"/"+tt.shell+"/"+tt.query, func(t *testing.T) {
			s := New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell).WithDisplayServer(tt.displayServer)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if !strings.Contains(results[0].Entry.Command, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}
