package search

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

// TestRecipesHandleCommonRequests pins the command family returned for
// requests that used to lose to a close but wrong neighbour. The table covers
// both the recipe data and the ranking rules that disambiguate it.
func TestRecipesHandleCommonRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"remove an empty directory", "rmdir {{path}}"},
		{"empty a directory", "find {{path}} -mindepth 1 -delete"},
		{"remove all files", "find {{path}} -mindepth 1 -delete"},
		{"deleting all files in a folder", "find {{path}} -mindepth 1 -delete"},
		{"delete everything in a folder", "find {{path}} -mindepth 1 -delete"},
		{"delete a user and their home directory", "sudo userdel -r {{user}}"},
		{"extract a tar.gz file", "tar xf {{path}}"},
		{"compress a folder", "tar czf {{destination}} {{path}}"},
		{"change file permissions", "chmod {{mode}} {{path}}"},
		{"format a disk", "sudo mkfs {{/dev/sdXY}}"},
		{"format a usb drive", "sudo mkfs.vfat {{/dev/sdX}}"},
		{"create a filesystem", "sudo mkfs {{/dev/sdXY}}"},
		{"find which files changed today", "find {{path}} -type f -mtime 0"},
		{"squash the last 3 commits", "git rebase -i HEAD~{{count}}"},
		{"rebase onto main", "git rebase {{branch}}"},
		{"scan a qr code", "zbarimg {{path}}"},
		{"generate a qr code", "qrencode -t ANSIUTF8 '{{pattern}}'"},
		{"measure how long a command takes", "time {{command}}"},
		{"undo a file change", "git restore {{path}}"},
		{"restore a deleted file", "git checkout {{commit}} -- {{path}}"},
		{"remove a git submodule", "git submodule deinit -f {{path}} && git rm -f {{path}}"},
		{"encrypt a file with a password", "gpg -c {{path}}"},
		{"delete all docker images", "docker rmi $(docker images -q)"},
		{"remove all docker containers", "docker rm -f $(docker ps -aq)"},
		{"stop all docker containers", "docker stop $(docker ps -q)"},
		{"delete all local branches", "git branch | grep -v '\\*' | xargs -r git branch -d"},
		{"see running processes", "ps aux"},
		{"change my shell", "chsh -s {{path/to/shell}}"},
		{"stash my changes", "git stash push"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

// TestRecipesHandleShortRequests pins the recipes that answer short,
// keyword-style requests. These labels are terser than the full test queries,
// so they catch descriptions that only match a long paraphrase.
func TestRecipesHandleShortRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		platform string
		shell    string
		query    string
		want     string
	}{
		{"linux", "bash", "acm wait for validation", `aws acm wait certificate-validated --region us-east-1 --certificate-arn {{arn}}`},
		{"osx", "bash", "admin shell command", `osascript -e 'do shell script "{{command}}" with administrator privileges'`},
		{"linux", "bash", "android screenshot pull", `adb -s {{device}} shell screencap -p /sdcard/{{name}}.png && adb -s {{device}} pull /sdcard/{{name}}.png {{destination}} && adb -s {{device}} shell rm /sdcard/{{name}}.png`},
		{"linux", "bash", "bat diff", `bat --diff {{path}}`},
		{"linux", "bash", "bat map syntax", `bat --map-syntax '{{glob}}:{{syntax}}' {{path}}`},
		{"linux", "bash", "count duplicate lines", `sort {{path}} | uniq -d | wc -l`},
		{"linux", "bash", "cpdf compress", `cpdf -compress {{path}} -o {{destination}}`},
		{"linux", "bash", "csvq tsv", `csvq -d '\t' 'select count(*) from stdin' < {{path}}`},
		{"linux", "bash", "find zip flatten paths", `find -L {{path}} -type f | zip -j {{archive}} -@`},
		{"linux", "bash", "git commit tree make commit object", `git commit-tree {{tree}} -p {{parent}} -m '{{message}}'`},
		{"linux", "bash", "git directory size", `du -sh .git`},
		{"linux", "bash", "git expire reflogs and gc", `git reflog expire --expire=now --all && git gc --prune=now --aggressive`},
		{"linux", "bash", "git reverse apply one file", `git show {{commit}} {{path}} | git apply -R`},
		{"linux", "bash", "glob ignore patterns", `GLOBIGNORE='{{pattern}}:{{pattern}}'`},
		{"linux", "bash", "jq walk", `jq 'walk(if type == "string" then ascii_downcase else . end)' {{path}}`},
		{"osx", "bash", "kext unload keyboard", `sudo kextunload /System/Library/Extensions/AppleUSBTopCase.kext/Contents/PlugIns/AppleUSBTCKeyboard.kext/`},
		{"linux", "bash", "load balancer rule", `az network lb rule create -g {{resource_group}} --lb-name {{lb}} -n {{rule}} --protocol {{protocol}} --frontend-port {{frontend_port}} --backend-port {{backend_port}} --frontend-ip-name {{frontend_ip}} --backend-pool-name {{backend_pool}} --probe-name {{probe}}`},
		{"linux", "bash", "network policy destination apps", `cf network-policies | grep '^{{source}}' | awk '{print $2}' | uniq`},
		{"linux", "bash", "network security group rule create", `az network nsg rule create -g {{resource_group}} --nsg-name {{nsg}} -n {{rule}} --priority {{priority}} --protocol {{protocol}} --destination-port-range {{port}}`},
		{"linux", "bash", "public IP create", `az network public-ip create -g {{resource_group}} -n {{public_ip}}`},
		{"linux", "bash", "regional size list", `az vm list-sizes -l {{location}} -o tsv`},
		{"linux", "bash", "resource group list", `az group list`},
		{"linux", "bash", "rg pattern file", `rg -f {{patterns_file}} {{path}}`},
		{"linux", "bash", "s3 enable public access", `aws s3api put-public-access-block --bucket {{bucket}} --public-access-block-configuration BlockPublicAcls=false,IgnorePublicAcls=false,BlockPublicPolicy=false,RestrictPublicBuckets=false`},
		{"linux", "bash", "s3 static website hosting", `aws s3api put-bucket-website --bucket {{bucket}} --website-configuration '{"IndexDocument":{"Suffix":"index.html"},"ErrorDocument":{"Key":"error.html"}}'`},
		{"linux", "bash", "tfenv switch version", `tfenv use {{version}}`},
		{"linux", "bash", "transaction details", `sudo dnf history info {{id}}`},
		{"linux", "bash", "unicode by code point", "{{name}}=$'\\U{{codepoint}}'"},
		{"linux", "bash", "unique ignoring case", `sort --unique --ignore-case {{path}}`},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			s := New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestPrintRequestsPreferPrinterCommands(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	tests := []struct {
		query string
		want  string
	}{
		{"print pdf cli", "lp -d"},
		{"print a pdf", "lp -d"},
		{"print document", "lp -d"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.HasPrefix(got, tt.want) {
				t.Errorf("Search(%q) = %q, want it to start with %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestWindowsPrintRequestsPreferDefaultPrinter(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "windows", "cmd")
	results := s.Search("print pdf", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	if got := results[0].Entry.Command; !strings.Contains(got, "-print-to-default") {
		t.Errorf("Search() = %q, want the default printer command", got)
	}
}

func TestPDFInformationRequestsDoNotPrint(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	for _, query := range []string{"pdf file information", "show pdf metadata"} {
		t.Run(query, func(t *testing.T) {
			results := s.Search(query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", query)
			}
			if got := results[0].Entry.Command; isPrintCommand(got) {
				t.Errorf("Search(%q) = %q, want a metadata command", query, got)
			}
		})
	}
}

func TestRecipesRemoveDirectoryRecursively(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	results := s.Search("remove a directory and everything in it", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	command := results[0].Entry.Command
	if !strings.HasPrefix(command, "rm ") ||
		(!strings.Contains(command, " -r ") && !strings.Contains(command, " --recursive ")) {
		t.Errorf("top = %q, want a recursive rm", command)
	}
}

func TestRmdirIsNotOfferedForNonEmptyRemoval(t *testing.T) {
	entries := []index.Entry{
		{Title: "rmdir", Description: "Remove an empty directory", Command: "rmdir {{path}}", Platform: "common"},
		{Title: "rm", Description: "Delete a directory and its contents", Command: "rm -r {{path}}", Platform: "common"},
		{Title: "find", Description: "Remove all files and directories inside a directory", Command: "find {{path}} -mindepth 1 -delete", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	results := s.Search("remove a directory and everything in it", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	if results[0].Entry.Command != "rm -r {{path}}" {
		t.Errorf("top = %q, want the recursive remove", results[0].Entry.Command)
	}
}

// TestRecipesHandleExtendedRequests pins a sample of the recipes adapted from
// public TIL collections and the common tools they cover.
func TestRecipesHandleExtendedRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"create a pull request", "gh pr create --fill"},
		{"clone a github wiki", "git clone https://github.com/{{owner}}/{{repo}}.wiki.git"},
		{"find the commit that introduced a bug", "git bisect start"},
		{"clone without downloading lfs files", "GIT_LFS_SKIP_SMUDGE=1 git clone"},
		{"query a parquet file", "duckdb -c \"SELECT * FROM '{{path}}' LIMIT 10;\""},
		{"convert parquet to json", "FORMAT JSON"},
		{"convert csv to parquet", "FORMAT PARQUET"},
		{"query a csv file directly with sql", "sqlite3 :memory:"},
		{"insert a csv into sqlite with sqlite-utils", "sqlite-utils insert"},
		{"list cloud run services", "gcloud run services list"},
		{"upload files to a google cloud bucket", "gsutil cp"},
		{"deploy a docker image to fly", "flyctl deploy"},
		{"create a searchable pdf from an image", "tesseract {{path}} {{destination}} -l eng pdf"},
		{"convert shapefile to geojson", "ogr2ogr -f GeoJSON"},
		{"find files that start with a bom", "rg --multiline"},
		{"convert git log to json", "git log --pretty=format"},
		{"read a password from 1password", "op item get"},
		{"compare two archives", "pkgdiff"},
		{"run a python script with inline dependencies", "uv run --script"},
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
