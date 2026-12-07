package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestBookOfSecretKnowledgeFollowupRecipeTricksRank covers the shell, text,
// file, process, networking, TLS, tracing, packet capture, and secure-deletion
// recipes added from the-book-of-secret-knowledge. Queries are written the way
// a reader would ask for the trick, not as the recipe description.
func TestBookOfSecretKnowledgeFollowupRecipeTricksRank(t *testing.T) {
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
		{"kill current shell", "kill the current shell process", "kill -9 $$"},
		{"separate stdout stderr", "send stdout and stderr to separate commands with process substitution", "> >(/bin/cmd_for_stdout)"},
		{"separate logs tee", "save stdout and stderr to separate logs while still printing both", "tee errorlog"},
		{"rm except extensions", "delete files whose names do not end with the listed extensions", "rm !(*.foo"},
		{"numeric range step", "loop over a numeric range with a step", "for ((i=1; i<=10; i+=2))"},
		{"join lines", "join a file's lines into one line using while read", "while read line"},
		{"detect su", "detect when the current shell was entered through su", "who -m"},
		{"clean bash shell", "start a clean bash shell with script without recording the session to a file", "script /dev/null -c bash"},
		{"stty foreground", "return a backgrounded shell to the foreground with raw input", "stty raw -echo; fg"},
		{"export term", "set a usable terminal type after entering a limited shell", "export TERM=xterm"},
		{"mail watch file", "use bash mail checking to watch a file for changes", "MAILPATH='$FILE_TO_WATCH"},
		{"awk labeled fields", "print selected fields with labels on separate lines with awk", `print "ip:\t"`},
		{"awk remove blank lines", "remove blank lines with awk NF", "awk NF {{path}}"},
		{"awk apache last hour", "print the last hour of an apache access log with awk and date", "1 hours ago"},
		{"sed delete range", "delete a numeric line range in place with sed", "sed -i -re '{{start}},{{end}}d'"},
		{"grep recursive flags", "search recursively case insensitively with grep -RnisI skipping binary files", "grep -RnisI"},
		{"grep double hyphen", "grep -- -- search for a literal double hyphen", "grep -- --"},
		{"grep drop blanks", "grep . save non-blank lines to output.txt", "grep . {{path}} >"},
		{"find chmod files", "change permissions only for files with find and chmod 664", "-exec chmod 664"},
		{"find chmod directories", "change permissions only for directories with find and chmod g+rwx", "-exec chmod g+rwx"},
		{"find user configs", "find a user's configuration files", "-user {{user}} -name '*.conf'"},
		{"find group configs", "find configuration files by group ignoring case", "-group {{group}} -iname '*.conf'"},
		{"find not user", "find files not owned by a user", `\! -user {{user}} -print`},
		{"find not group", "find files not owned by a group", `\! -group {{group}}`},
		{"find user permission", "find a user's files with owner read and write permission", "-perm -u+rw"},
		{"find hard links", "find hard links to a file on the same filesystem", "-xdev -samefile"},
		{"find recent stat", "list the most recently modified files with timestamps", "stat --format '%Y"},
		{"find replace skip git", "replace text recursively with find while skipping git and handling odd filenames", "find . -not -path '*/"},
		{"find rename in place", "rename matching files in place while walking a tree", "-execdir bash -c 'mv -v"},
		{"find suid sgid", "list suid and sgid executables", "-perm -4000 -o -perm -2000"},
		{"tar system archive", "archive the system while excluding virtual filesystems and mounts", "--exclude=proc/*"},
		{"dd write stdin", "pipe a string to dd to write it to a file", `echo "string" | dd of=`},
		{"shred file ten times", "overwrite a file ten times zero the final pass then remove it", "shred -vfuz -n 10"},
		{"shred device random pass", "overwrite a device with one random pass", "shred --verbose --random-source=/dev/urandom"},
		{"badblocks random test", "destructively test a device with random patterns", "badblocks -s -w -t random"},
		{"fuser kill file users", "interactively kill the processes using a file with fuser", "fuser -ki"},
		{"fuser sighup", "send sighup to the processes using a file", "fuser -k -HUP"},
		{"fuser mount users", "show the processes using a filesystem or block device", "fuser -mv"},
		{"lsof ipv4 listeners", "list ipv4 listening sockets in aligned columns", "lsof -Pni4"},
		{"lsof user directory", "show one user's open files under a directory", "lsof -u {{user}} -a +D"},
		{"ps processes per user", "count running processes per user with ps", "ps hax -o user"},
		{"vmstat summary", "show event counters and memory statistics with vmstat", "vmstat -s"},
		{"vmstat slab", "show kernel slab cache usage with vmstat", "vmstat -m"},
		{"last wtmp reboot", "compare the previous and current wtmp files to tell an expected reboot from a panic", `echo "Expected reboot"`},
		{"init runlevel six", "reboot by re-executing init at runlevel 6", "exec /sbin/init 6"},
		{"setfacl restore chmod", "restore execute permission on chmod using an acl", "setfacl --set u::rwx"},
		{"curl headers user agent", "follow redirects and print response headers with a custom user agent", "curl -Iks --location -X GET -A"},
		{"curl headers proxy", "print response headers through a local http proxy", "--proxy http://127.0.0.1"},
		{"curl resume download", "resume a partial download with curl", "curl -o {{destination}} -C -"},
		{"curl numbered range", "request a numbered range of urls with curl globbing", "curl -ks '{{url}}?[1-20]'"},
		{"ssh force password", "force password authentication for one ssh connection", "PreferredAuthentications=password"},
		{"ssh interactive bash", "open an interactive shell with ssh -tt without running the remote login scripts", "ssh -tt"},
		{"ssh local forward", "keep a local port forward open with ssh -nNT -L without starting a shell", "ssh -nNT -L"},
		{"ssh remote forward", "keep a remote port forward open with ssh -nNT -R without starting a shell", "ssh -nNT -R"},
		{"ssh commands from file", "run commands read from a local file on a remote host", "$(<{{path}})"},
		{"ssh dated log", "record an ssh session to a dated log file", "tee -a {{path}}/$(date"},
		{"dig any records", "print every dns answer record for a domain with dig any", "dig {{domain}} ANY +noall +answer"},
		{"openssl inspect endpoint", "inspect a tls endpoint certificate chain extensions and ocsp status", "-tlsextdebug -status"},
		{"openssl test cipher", "test a specific tls cipher against a host", "openssl s_client -cipher 'AES128-SHA'"},
		{"openssl protected rsa key", "generate a passphrase protected rsa private key with aes128", "genrsa -aes128"},
		{"openssl remove passphrase", "remove a passphrase from a private key with openssl rsa", "openssl rsa -in {{path}} -out {{destination}}"},
		{"openssl encrypt key", "encrypt an existing private key with a passphrase using openssl rsa aes128", "openssl rsa -aes128"},
		{"openssl check key", "check that a private key is valid with openssl rsa check", "openssl rsa -check"},
		{"openssl rsa public key", "extract the public key from a private key with openssl rsa pubout", "openssl rsa -pubout"},
		{"openssl key and csr", "generate a private key and a csr in one command with openssl req", "-newkey rsa:2048 -nodes"},
		{"openssl csr from cert", "generate a csr from an existing certificate with openssl x509toreq", "x509toreq"},
		{"openssl list curves", "list the available elliptic curves with openssl ecparam", "openssl ecparam -list_curves"},
		{"openssl ecdsa text", "print an ecdsa private key and its parameters", "openssl ec -in {{path}} -noout -text"},
		{"openssl ecdsa public key", "extract an ecdsa public key with openssl pkey", "openssl pkey -in {{path}} -pubout"},
		{"openssl prime256v1", "generate an ecdsa key on the prime256v1 curve", "openssl ecparam -out {{destination}} -name prime256v1 -genkey"},
		{"openssl x25519", "generate an x25519 private key", "openssl genpkey -algorithm x25519"},
		{"openssl ecc key and csr", "generate an ecc private key and a csr in sequence", "openssl ecparam -out {{key}} -name prime256v1 -genkey; openssl req"},
		{"openssl self signed existing key", "generate a self signed certificate from an existing private key", "openssl req -key {{path}} -nodes -x509"},
		{"openssl sign csr", "sign a csr into a self signed certificate", "openssl x509 -signkey"},
		{"openssl dhparam", "generate diffie hellman parameters with openssl", "openssl dhparam -out {{destination}} 2048"},
		{"openssl pkeyparam", "display diffie hellman parameters with openssl pkeyparam", "openssl pkeyparam -in {{path}} -text"},
		{"openssl pfx key only", "extract only the private key from a pfx file", "openssl pkcs12 -in {{path}} -nocerts"},
		{"openssl p7b certificates", "extract certificates from a p7b file", "openssl pkcs7 -inform DER"},
		{"openssl der to pem", "convert der to pem with openssl x509 -inform der", "openssl x509 -in {{path}} -inform der -outform pem"},
		{"openssl pem to der", "convert pem to der with openssl x509 -outform der", "openssl x509 -in {{path}} -outform der"},
		{"openssl rsa text", "print an rsa private key with openssl rsa text", "openssl rsa -noout -text -in"},
		{"openssl public key text", "print a public key with openssl pkey text", "openssl pkey -noout -text -pubin"},
		{"openssl verify public key", "verify that a public key parses and print ok", `echo -en "OK`},
		{"openssl csr text", "print a certificate signing request", "openssl req -text -noout"},
		{"openssl key csr modulus", "check that a private key and a csr match with modulus", "openssl req -noout -modulus"},
		{"openssl save session", "save a tls 1.3 session so a later connection can resume it", "-sess_out session.pem"},
		{"openssl early data", "send tls 1.3 early data from a saved session", "-sess_in session.pem -early_data"},
		{"gpg list packets", "list the packets inside an encrypted file with gpg", "gpg --batch --list-packets"},
		{"strace network syscalls", "trace network syscalls for matching processes with timing and long string limits", "strace -f -e trace=network"},
		{"strace bind", "trace the bind syscall while opening a listener", "strace -f -e trace=bind"},
		{"vimdiff hex dumps", "compare two binaries by their hex dumps with vimdiff", "vimdiff <(hexdump -C"},
		{"git colored graph", "show a compact colored commit graph with refs age and author", "git log --graph --pretty=format"},
		{"python base64 encode", "base64 encode a string with python", "python -m base64 -e"},
		{"python base64 decode", "base64 decode a string with python", "python -m base64 -d"},
		{"python simple http server", "serve the current directory with python 2 simple http server", "python -m SimpleHTTPServer"},
		{"perl newlines to spaces", "replace newlines with spaces using perl", `perl -p -e 's/\n/ /'`},
		{"perl first twenty", "print only the first 20 lines of each matching file with perl", "perl -pe 'exit if $. > 20'"},
		{"perl tabs to spaces", "replace tabs with two spaces in place with perl", `perl -p -i -e 's/\t/  /g'`},
		{"perl count file", "count lines and characters in a file with perl", "perl -lne"},
		{"tcpdump icmp", "capture only icmp packets with tcpdump", "tcpdump -nei {{interface}} icmp"},
		{"tcpdump tcp or udp", "decode traffic and check whether a service uses tcp or udp", "tcp port 22 -vv -X"},
		{"tcpdump between keywords", "extract packet data between two keywords with tcpdump and sed", "/username/,/=ldap/"},
		{"tcpdump credentials", "capture cleartext http credentials with tcpdump", "pass=|pwd="},
		{"tcpdump get post", "capture only http get and post requests by matching the first payload bytes", "0x47455420"},
		{"tcpdump http requests", "show only http requests and host headers with tcpdump", "POST /|GET /|Host:"},
		{"tcpdump rank hosts", "rank hosts by packet count with tcpdump", "uniq -c | sort -nr | head -n 20"},
		{"tcpdump rfc1918", "exclude traffic that both starts and ends on rfc 1918 networks", "not (src net (10 or"},
		{"tcpick replay", "replay a packet capture continuously in the terminal with tcpick", "tcpick -a -C -r"},
		{"ngrep port 443", "match a pattern in traffic on port 443 with ngrep", `ngrep -d {{interface}} "{{pattern}}" port 443`},
		{"ngrep source host", "match a pattern from one source host and port with ngrep", "src host {{host}} and port 443"},
		{"ngrep save packets", "save matching packets to a file with ngrep", "-qt -O {{path}}"},
		{"ngrep http tcp", "show http traffic over tcp with ngrep", "ngrep -d {{interface}} -qt 'HTTP'"},
		{"ngrep user agent", "match http user agent strings with ngrep", "User-Agent: curl*"},
		{"hping3 syn flood", "run a syn flood against an authorized test host with hping3", "--flood --rand-source"},
		{"nmap fast open", "fast scan a subnet and show only open ports", "nmap -F --open"},
		{"nmap grepable nikto", "pass grepable nmap output to nikto", "nikto.pl -h -"},
		{"netstat banners", "grab banners from local ipv4 listening ports with netstat and nc", "netstat -nlt"},
		{"nc keep listening", "listen for connections and keep accepting after each one with nc", "nc -kl"},
		{"nc udp scan", "scan a host's udp ports with nc", "nc -vzu {{host}} 1-65535"},
		{"nc serve shell", "serve a shell on a listening port with nc", "nc -l {{port}} -e /bin/bash"},
		{"nc reverse shell", "reverse shell backed by a fifo with netcat", "mkfifo /tmp/f"},
		{"nc receive tar", "receive a stream of archives repeatedly using while true with nc and extract them", "nc -l {{port}} | tar -xvf -"},
		{"nc http date", "run a minimal http server from nc that responds HTTP/1.1 200 OK and the date", "HTTP/1.1 200 OK"},
		{"nc serve index", "serve index html repeatedly over netcat", "Content-Length: $(wc -c <index.html)"},
		{"nc tcp proxy", "create a single use tcp proxy with nc", `nc -l -p 2000 -c "nc {{host}} 3000"`},
		{"nc udp proxy", "create a single use udp proxy with nc", `nc -l -u -p 2000 -c "nc -u {{host}} 3000"`},
		{"busybox httpd", "start a static http server with busybox", "busybox httpd -p"},
		{"busybox chmod", "restore chmod execute permission with busybox", "/bin/busybox chmod 0700"},
		{"certbot www domain", "request one certificate for a domain and its www host with certbot", "certbot certonly -d {{domain}} -d www.{{domain}}"},
		{"certbot wildcard dns", "request a wildcard certificate with a manual dns challenge", "--preferred-challenges=dns"},
		{"scrub device", "overwrite a device with the dod pattern using scrub", "scrub -p dod {{device}}"},
		{"scrub recursive", "recursively scrub files with the dod pattern", "scrub -p dod -r"},
		{"srm remove", "securely remove a file with srm", "srm -vz"},
		{"sfill free space", "securely fill the free space on a filesystem", "sfill -vz"},
		{"sdmem wipe ram", "wipe free ram with sdmem", "sdmem -v"},
		{"sswap wipe swap", "disable swap and wipe the swap device", "sswap -vz"},
		{"dump filesystem", "dump a filesystem to a file with dump", "dump -y -u -f"},
		{"restore dump", "restore a dump archive with restore", "restore -rf"},
		{"whois asn subnets", "list the subnets announced by an autonomous system with whois", "whois.radb.net"},
		{"dns json api", "resolve a domain through the dns over https json api with curl", `dns.google.com/resolve?name={{domain}}&type=A" | jq .`},
		{"dns first ip", "extract the first resolved ip from dns google", "jq -r '.Answer[0].data'"},
		{"ip api asn", "look up the autonomous system for an ip address with curl using ip-api.com", "ip-api.com/line"},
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
