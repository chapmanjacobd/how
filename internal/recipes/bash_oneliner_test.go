package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestBashOnelinerRecipeTricksRank covers the commands harvested from
// onceupon/Bash-Oneliner. Queries are written the way a reader would ask for
// the trick, not as the recipe description.
func TestBashOnelinerRecipeTricksRank(t *testing.T) {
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
		{"idle logout", "log out an idle bash shell after a period of inactivity", "TMOUT=10"},
		{"single keypress", "wait for a single keypress without echoing it or pressing enter", "read -rsp"},
		{"reread history", "reread the bash history file after editing it", "history -r"},
		{"truncate file", "truncate a file to zero length creating it if needed", "> {{path}}"},
		{"completion words", "register a fixed list of words for tab completion of a command", "complete -W"},
		{"first character", "extract the first character of a variable with parameter expansion", "echo ${var%%"},
		{"leading zero array", "remove a leading zero from each array element", "${var[@]#0}"},
		{"grep alternation", "turn a space separated list of words into a grep alternation", "${patterns// "},
		{"file into variable", "read a file into a variable without an external command", "foo=$(<"},
		{"sum with bc", "sum the numbers from 1 to 10 with paste and bc", "seq 10 | paste -sd+ | bc"},
		{"bc power", "raise a number to a power with bc", "| bc"},
		{"awk column difference", "sum the difference between two tab separated columns with awk", "SUM+=$3-$2"},
		{"increment variable", "increment a numeric variable in place", "((var++))"},
		{"printf repeat", "repeat a line of text five times with printf", "printf '{{text}}"},
		{"brace product", "generate the cartesian product of two brace expansions", "echo {1,2}{1,2}"},
		{"count empty lines", "count the empty lines in a file", "grep -c '^$'"},
		{"count matching lines", "count the lines that match a pattern", "grep -c {{pattern}}"},
		{"first match only", "stop after the first matching line", "grep -m 1"},
		{"recursive no filename", "search recursively and omit the filename prefixes", "grep -rh"},
		{"extract ipv4", "extract ipv4 addresses with an extended regular expression", "grep -Eo"},
		{"grep lookaround", "extract text between two markers with pcre lookbehind and lookahead", "grep -oP '(?<="},
		{"grep reset operator", "extract the contents of parentheses with the pcre reset operator", `\K`},
		{"grep literal tab", "match a literal tab with ansi-c quoting", `grep $'\t'`},
		{"grep either string", "match either of two strings with a vertical bar alternation", `grep '{{a}}\|{{b}}'`},
		{"grep skip devices", "skip devices while searching a directory with grep", "grep -d skip"},
		{"delete line range", "delete a numeric line range with sed", "sed '{{start}},{{end}}d'"},
		{"delete matching in place", "delete matching lines case insensitively in place", "'/{{pattern}}/Id'"},
		{"delete last line", "delete the last line of a file", "sed '$d'"},
		{"remove last character", "remove the last character of the last line", "sed -i '$ s/.$//'"},
		{"prefix first line", "add a prefix only to the first line", "sed -i '1s/^/"},
		{"suffix last line", "append a suffix only to the last line", "sed '$s/$/"},
		{"insert before lines", "insert text before specific line numbers", "sed -e '1i"},
		{"newline every four", "insert a newline every four characters", `sed 's/.\{4\}/&\n/g'`},
		{"comma per file", "append a comma to the last line of each file while concatenating json", "sed -s '$a,'"},
		{"every third line", "print every third line beginning with line 3", "sed -n '0~3p'"},
		{"trailing commas", "remove trailing commas from each line", "sed 's/,$//'"},
		{"insert after third", "insert a hash after the third character using extended regex", "sed -r -e 's/^.{3}/&#/'"},
		{"alternate delimiter", "use a different delimiter to replace slashes in paths", "sed 's=/="},
		{"awk shell variables", "pass shell variables into awk with -v", "awk -v a="},
		{"line number length", "print each line number with its character count using awk", "print NR, length($0)"},
		{"field count", "print the number of fields on each line with awk", "print NF"},
		{"reverse columns", "reverse the first two columns", "print $2, $1"},
		{"first field comma", "print lines whose first field contains a comma", "awk '$1 ~ /,/'"},
		{"expand csv column", "expand a comma separated column with awk into one row per value", "split($2, a,"},
		{"seventh match stop", "stop printing after the seventh occurrence of a pattern", "--N <= 0"},
		{"drop last column", "remove the last column from every line", "NF{NF-=1}"},
		{"join files", "join two files on the first column with a lookup", "NR==FNR"},
		{"subtract previous row", "subtract the previous row value from the current row", "prev5"},
		{"prefix column tabs", "prefix one column while keeping tab separated output", "BEGIN{OFS="},
		{"sort fields in line", "sort the fields within each line with gawk asort", "asort(a)"},
		{"awk file counters", "show the file name global record number and per file record number", "FILENAME, NR, FNR"},
		{"xargs tab delimiter", "split input on tabs instead of whitespace", "xargs -d"},
		{"xargs three args", "pass three arguments per command invocation", "xargs -n 3"},
		{"xargs trace", "print each command before running it with xargs", "xargs -t"},
		{"xargs prompt head", "prompt before running head once per input line", "xargs -L 1 -p head"},
		{"xargs limits", "show the command line length limits that apply to xargs", "xargs --show-limits"},
		{"move first hundred", "move the first 100 files into a directory", "head -100 | xargs"},
		{"xargs count lines", "count the lines in every file in the current directory", "xargs -n1 wc -l"},
		{"collapse listing", "collapse a multi line listing onto one line", "ls -l | xargs"},
		{"grep every line", "use every line of a file as a separate grep pattern", "xargs -I {} grep {}"},
		{"replace in tree", "replace text in every matching php file under a tree with find exec sed", "-exec sed -i"},
		{"copy spaced names", "copy files with spaces in their names while preserving metadata", "-print0 | xargs -0"},
		{"find base names", "print only the base names of matching files with find", `-printf '%f\n'`},
		{"run in directory", "run a command with the condition that changing into a directory succeeds", "if cd {{dir}}"},
		{"empty variable", "test whether a variable is empty", `[ -z "$var" ]`},
		{"nonempty variable", "check a non empty variable with test and a fallback", "test -n"},
		{"broken symlink exists", "test whether a path exists including a broken symlink", "[ -e {{path}} ] || [ -L"},
		{"arithmetic condition", "use an arithmetic expression as an if condition", "if (( x >= 5 ))"},
		{"numeric comparison", "compare a numeric string with double brackets and -gt", "if [[ $age -gt 21 ]]"},
		{"directory per line", "create one directory for every line in a file", "for dir in $(<"},
		{"pause per line", "print a file line by line and pause for a key between lines", "read -n1"},
		{"process substitution columns", "read three columns from process substitution and subtract two of them", "done < <("},
		{"wait for exit", "wait for a program to exit then run another command", "pidof"},
		{"random sleep", "sleep for a random duration between one and five seconds", "$RANDOM"},
		{"nanosecond time", "print the time with nanosecond precision", `date +"%T.%N"`},
		{"wget one level", "download one level of a page and keep only one file type", "wget -r -l1"},
		{"curl upload", "upload a file with an http put request", "curl --upload-file"},
		{"download if missing", "download a file only when it is missing or empty", "if [ ! -s"},
		{"ssh copy identity", "install a public key using a specific private key identity", "ssh-copy-id -i"},
		{"interface mtu", "set the maximum transmission unit on an interface", "ifconfig {{interface}} mtu"},
		{"nmcli reload", "reload networkmanager connection profiles from disk", "nmcli connection reload"},
		{"root guard", "exit unless the script is running as root", "$EUID"},
		{"memory snapshots", "print ten memory snapshots at one second intervals", "free -c 10"},
		{"ps memory sort", "show the processes using the most memory with custom columns", "ps -eo"},
		{"ps tree", "display the process list as a tree", "ps aux --forest"},
		{"du top ten", "show the ten largest items under a directory in kilobytes", "du -sk /var/log/*"},
		{"pgrep quiet", "test whether a process is running without printing its pid", "pgrep -q"},
		{"compgen groups", "show every group name known to the shell", "compgen -g"},
		{"set quota", "set a user's soft and hard block quotas on a filesystem", "setquota"},
		{"wall no banner", "broadcast a message without the banner header", "wall -n"},
		{"kill user processes", "kill all processes belonging to a user by real uid", "pkill -U"},
		{"kill long running processes", "pkill long running processes", "pkill --older {{seconds}} {{pattern}}"},
		{"kill processes older than a duration", "pkill older", "pkill --older {{seconds}} {{pattern}}"},
		{"hardware platform", "print the hardware platform name", "uname -i"},
		{"sysv runlevel", "print the current sysv runlevel", "who -r"},
		{"journal file since", "read a saved journal file from a specific date onward", "journalctl --file"},
		{"enabled units", "list the systemd unit files that are enabled", "systemctl list-unit-files | grep enabled"},
		{"disk identity", "list disks with kernel name model vendor size and rotational flag", "lsblk -io"},
		{"pci network color", "list pci network controllers with colored matches", "lspci | grep -Ei --color"},
		{"tee several files", "copy one file to several destinations in a single pass", "tee <{{source}}"},
		{"diff ignore cr", "compare files while ignoring carriage returns at line ends", "diff {{file1}} {{file2}} --strip-trailing-cr"},
		{"paste pairs", "combine pairs of lines into single tab separated rows", "paste - -"},
		{"paste four lines", "combine groups of four lines into single rows", "paste - - - -"},
		{"fastq to fasta", "convert fastq records to fasta in one pipeline", "fastq"},
		{"split numeric", "split a file into 1000 line chunks with numeric suffixes", "split -d -l 1000"},
		{"split bytes", "split a file into 10 byte chunks with ten character suffixes", "split -b 10 -a 10"},
		{"zcat sibling", "decompress a gzipped file with zcat to a sibling name", "zcat {{path}}.gz"},
		{"echo no newline", "print text without a trailing newline", "echo -e"},
		{"final path component", "extract the final path component from each line", "rev | cut -d/ -f1 | rev"},
		{"stable field sort", "sort by the third field while keeping equal keys stable", "sort -k3,3 -s"},
		{"right align column", "right align a column by reversing formatting and reversing again", "rev | column -t | rev"},
		{"expand uniq counts", "expand uniq -c counts back into repeated lines", `yes "$b"`},
		{"decimal to binary", "convert a decimal number to eight bit binary with a brace expansion lookup table", "D2B=("},
		{"background log", "start a command in the background with stdout and stderr in one file", "&> {{log}} &"},
		{"pipe both streams", "use bash shorthand for piping stdout and stderr to tee", "|& tee"},
		{"background subshell", "start two commands sequentially in a background subshell", "(sleep 2; sleep 3) &"},
		{"rsync ignore existing", "copy only files that do not exist at the destination with rsync", "--ignore-existing"},
		{"temp directory", "create a temporary directory and change into it", "mktemp -d)"},
		{"create on cd failure", "create a missing directory with cd or mkdir when cd fails", "cd {{dir}} || mkdir"},
		{"zip without entries", "zip a directory contents without storing directory entries", "zip -r -D"},
		{"openssl base64", "base64 encode a file's binary md5 digest", "openssl md5 -binary"},
		{"tmux detached", "create a detached named tmux session", "tmux new -s"},
		{"tmux panes sync", "send keystrokes to every pane in the current tmux window", "synchronize-panes"},
		{"tmux even rows", "distribute tmux panes into evenly sized rows", "even-vertical"},
		{"tmux even columns", "distribute tmux panes into evenly sized columns", "even-horizontal"},
		{"ipmi power status", "query the power state of a server over ipmi", "power status"},
		{"ipmi power on", "power on a server over ipmi", "power on"},
		{"ipmi identify light", "turn on the chassis identify light for 255 seconds", "chassis identify 255"},
		{"ipmi temperature", "list temperature sensors from an ipmi device", "sensors | grep -i Temp"},
		{"ipmi bmc reset", "perform a cold reset of the baseboard management controller", "bmc reset cold"},
		{"ipmi lan print", "print the bmc lan configuration for channel 1", "lan print 1"},
		{"ipmi lan address", "set the bmc lan ip address on channel 1 over the lan interface", "lan set 1 ipaddr"},
		{"count seagate disks", "count seagate scsi or sata disks", "lsscsi | grep SEAGATE"},
		{"saved sar file", "read the latest entries from a saved sar data file", "sar -f"},
		{"mail attachment", "send mail with an attachment and subject", "mail -a"},
		{"xls to csv", "convert an excel workbook to csv text", "xls2csv"},
		{"markdown man page", "render a remote markdown document as a man page", "pandoc -f markdown -t man"},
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
