package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestBookOfSecretKnowledgeRecipeTricksRank covers shell, networking, and
// certificate recipes harvested from the-book-of-secret-knowledge. Queries are
// written the way a reader would ask for the one-liner, not as its description.
func TestBookOfSecretKnowledgeRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		platform string
		shell    string
		query    string
		want     string
	}{
		{
			name:     "lsof internet connections",
			platform: "linux",
			shell:    "bash",
			query:    "show processes with open internet connections",
			want:     "lsof -P -i -n",
		},
		{
			name:     "lsof largest open files",
			platform: "linux",
			shell:    "bash",
			query:    "show the largest open files under a path",
			want:     "lsof {{path}}",
		},
		{
			name:     "fuser udp port",
			platform: "linux",
			shell:    "bash",
			query:    "show the process listening on a udp port",
			want:     "fuser -v {{port}}/udp",
		},
		{
			name:     "ps scrollable tree",
			platform: "linux",
			shell:    "bash",
			query:    "show a scrollable process tree with details",
			want:     "ps awwfux",
		},
		{
			name:     "top matching processes",
			platform: "linux",
			shell:    "bash",
			query:    "monitor only processes matching a name",
			want:     "top -p",
		},
		{
			name:     "vmstat disk summary",
			platform: "linux",
			shell:    "bash",
			query:    "show a summary of disk operations",
			want:     "vmstat -D",
		},
		{
			name:     "iostat disk only",
			platform: "linux",
			shell:    "bash",
			query:    "show only disk utilization",
			want:     "iostat 2 10 -t -m -d",
		},
		{
			name:     "diff command output",
			platform: "linux",
			shell:    "bash",
			query:    "compare the output of two commands",
			want:     "diff <(",
		},
		{
			name:     "vimdiff json",
			platform: "linux",
			shell:    "bash",
			query:    "compare two json files side by side",
			want:     "vimdiff <(jq -S",
		},
		{
			name:     "tail top ip addresses",
			platform: "linux",
			shell:    "bash",
			query:    "show the top ip addresses in an access log",
			want:     "uniq -c",
		},
		{
			name:     "cpulimit process",
			platform: "linux",
			shell:    "bash",
			query:    "limit a process to 50 percent cpu",
			want:     "cpulimit -p",
		},
		{
			name:     "taskset one core",
			platform: "linux",
			shell:    "bash",
			query:    "run a command on one cpu core",
			want:     "taskset -c 0",
		},
		{
			name:     "who boot time",
			platform: "linux",
			shell:    "bash",
			query:    "show the system boot time from login records",
			want:     "who -b",
		},
		{
			name:     "screen detached",
			platform: "linux",
			shell:    "bash",
			query:    "start a detached screen session",
			want:     "screen -d -m",
		},
		{
			name:     "du biggest directories",
			platform: "linux",
			shell:    "bash",
			query:    "show the twenty biggest directories with human readable sizes",
			want:     "du {{path}}",
		},
		{
			name:     "openssl certificate chain",
			platform: "linux",
			shell:    "bash",
			query:    "test a tls connection and print the certificate chain",
			want:     "s_client",
		},
		{
			name:     "openssl self signed",
			platform: "linux",
			shell:    "bash",
			query:    "generate a self signed certificate",
			want:     "openssl req -x509",
		},
		{
			name:     "openssl key cert match",
			platform: "linux",
			shell:    "bash",
			query:    "check whether a private key and certificate match",
			want:     "modulus",
		},
		{
			name:     "tcpdump host port",
			platform: "linux",
			shell:    "bash",
			query:    "capture traffic for a host and port",
			want:     "tcpdump -ne",
		},
		{
			name:     "tcpdump user agent",
			platform: "linux",
			shell:    "bash",
			query:    "extract http user agent headers from traffic",
			want:     "User-Agent:",
		},
		{
			name:     "ngrep payload",
			platform: "linux",
			shell:    "bash",
			query:    "search packet payloads for a string",
			want:     "ngrep -d",
		},
		{
			name:     "hping3 syn",
			platform: "linux",
			shell:    "bash",
			query:    "send a tcp syn packet to a port",
			want:     "hping3",
		},
		{
			name:     "netcat directory transfer",
			platform: "linux",
			shell:    "bash",
			query:    "send a directory over tcp with tar",
			want:     "tar czf -",
		},
		{
			name:     "gnutls sni",
			platform: "linux",
			shell:    "bash",
			query:    "test a tls connection without sni using gnutls",
			want:     "gnutls-cli --disable-sni",
		},
		{
			name:     "socat remote port",
			platform: "linux",
			shell:    "bash",
			query:    "test a remote tcp port with socat",
			want:     "socat - TCP4",
		},
		{
			name:     "netstat remote hosts",
			platform: "linux",
			shell:    "bash",
			query:    "show the number of connections per remote host",
			want:     "ESTABLISHED",
		},
		{
			name:     "rsync dry run",
			platform: "linux",
			shell:    "bash",
			query:    "preview rsync changes without copying",
			want:     "rsync -avn",
		},
		{
			name:     "host soa record",
			platform: "linux",
			shell:    "bash",
			query:    "show the soa record for a domain",
			want:     "host -t SOA",
		},
		{
			name:     "dig answer only",
			platform: "linux",
			shell:    "bash",
			query:    "show only the answer section",
			want:     "dig +noall +answer",
		},
		{
			name:     "certbot rsa key",
			platform: "linux",
			shell:    "bash",
			query:    "generate a certificate with a 4096 bit key",
			want:     "--rsa-key-size 4096",
		},
		{
			name:     "awk last column",
			platform: "linux",
			shell:    "bash",
			query:    "print the last column of a file",
			want:     "awk '{print $NF}'",
		},
		{
			name:     "awk long lines",
			platform: "linux",
			shell:    "bash",
			query:    "print lines longer than 80 characters",
			want:     "length > 80",
		},
		{
			name:     "grep multiple patterns",
			platform: "linux",
			shell:    "bash",
			query:    "search for multiple patterns",
			want:     "grep -e",
		},
		{
			name:     "chmod remove executable",
			platform: "linux",
			shell:    "bash",
			query:    "remove executable permissions from files in the current directory",
			want:     "chmod -R -x",
		},
		{
			name:     "tr non printable",
			platform: "linux",
			shell:    "bash",
			query:    "remove non-printable characters",
			want:     "tr -cd",
		},
		{
			name:     "reset terminal",
			platform: "linux",
			shell:    "bash",
			query:    "reset a garbled terminal",
			want:     "reset",
		},
		{
			name:     "strace children",
			platform: "linux",
			shell:    "bash",
			query:    "trace a process and its child processes",
			want:     "strace -f -p",
		},
		{
			name:     "script record session",
			platform: "linux",
			shell:    "bash",
			query:    "record a terminal session with timing",
			want:     "script --timing",
		},
		{
			name:     "dd progress",
			platform: "linux",
			shell:    "bash",
			query:    "report progress of a running dd",
			want:     "killall -USR1 dd",
		},
		{
			name:     "readlink executable",
			platform: "linux",
			shell:    "bash",
			query:    "show the executable path of a process",
			want:     "/proc/{{pid}}/exe",
		},
		{
			name:     "mount remount rw",
			platform: "linux",
			shell:    "bash",
			query:    "remount a filesystem as read write",
			want:     "mount -o remount,rw",
		},
		{
			name:     "gpg export key",
			platform: "linux",
			shell:    "bash",
			query:    "export a public key in ascii armor",
			want:     "gpg --export --armor",
		},
		{
			name:     "httpie headers",
			platform: "linux",
			shell:    "bash",
			query:    "show request and response headers with httpie",
			want:     "http -p Hh",
		},
		{
			name:     "ssh jump host",
			platform: "linux",
			shell:    "bash",
			query:    "connect to a host through a jump host",
			want:     "ssh -t",
		},
		{
			name:     "ssh public key from private",
			platform: "linux",
			shell:    "bash",
			query:    "extract an ssh public key from an ssh private key with ssh-keygen",
			want:     "ssh-keygen -y",
		},
		{
			name:     "ssh known hosts fingerprints",
			platform: "linux",
			shell:    "bash",
			query:    "list the fingerprints in a known hosts file",
			want:     "ssh-keygen -l",
		},
		{
			name:     "python ssl web server",
			platform: "linux",
			shell:    "bash",
			query:    "start a static web server with ssl",
			want:     "load_cert_chain",
		},
		{
			name:     "perl replace with backup",
			platform: "linux",
			shell:    "bash",
			query:    "search and replace in place with a backup",
			want:     "perl -pi.bak",
		},
		{
			name:     "perl keep between patterns",
			platform: "linux",
			shell:    "bash",
			query:    "keep only lines between two patterns in place with a backup",
			want:     "perl -ni.bak",
		},
		{
			name:     "nmap all tcp ports",
			platform: "linux",
			shell:    "bash",
			query:    "scan all tcp ports with service detection",
			want:     "nmap -p 1-65535",
		},
		{
			name:     "dns google resolve",
			platform: "linux",
			shell:    "bash",
			query:    "resolve a domain with dns google",
			want:     "dns.google",
		},
		{
			name:     "bash dev tcp port check",
			platform: "linux",
			shell:    "bash",
			query:    "test whether a remote tcp port is open with dev tcp",
			want:     "/dev/tcp",
		},
		{
			name:     "disown background jobs",
			platform: "linux",
			shell:    "bash",
			query:    "close the shell but leave background jobs running",
			want:     "disown -a",
		},
		{
			name:     "fc history no line numbers",
			platform: "linux",
			shell:    "sh",
			query:    "show shell history without line numbers",
			want:     "fc -l -n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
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
