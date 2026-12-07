package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestRTFMRecipeTricksRank covers recipes harvested from jayamorin/rtfm.
// Queries are written the way a reader would ask for the operation.
func TestRTFMRecipeTricksRank(t *testing.T) {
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
			name:     "replace variable prefix",
			platform: "linux",
			shell:    "bash",
			query:    "substitute text at the start of a bash parameter",
			want:     "echo \"${var/#{{old}}/{{new}}}\"",
		},
		{
			name:     "replace variable suffix",
			platform: "linux",
			shell:    "bash",
			query:    "substitute text at the end of a bash parameter",
			want:     "echo \"${var/%{{old}}/{{new}}}\"",
		},
		{
			name:     "negative offset substring",
			platform: "linux",
			shell:    "bash",
			query:    "extract a substring counting backward from the end of a variable",
			want:     "echo \"${var: -{{offset}}:{{length}}}\"",
		},
		{
			name:     "lowercase first character",
			platform: "linux",
			shell:    "bash",
			query:    "lowercase the first character of a variable",
			want:     "echo \"${var,}\"",
		},
		{
			name:     "toggle first character case",
			platform: "linux",
			shell:    "bash",
			query:    "toggle the case of the first character of a variable",
			want:     "echo \"${var~}\"",
		},
		{
			name:     "toggle every character case",
			platform: "linux",
			shell:    "bash",
			query:    "toggle the case of every character in a variable with parameter expansion",
			want:     "echo \"${var~~}\"",
		},
		{
			name:     "copy array",
			platform: "linux",
			shell:    "bash",
			query:    "copy a bash array into a new array",
			want:     "copy=(\"${arr[@]}\")",
		},
		{
			name:     "concatenate arrays",
			platform: "linux",
			shell:    "bash",
			query:    "concatenate two bash arrays into a new array",
			want:     "all=(\"${a[@]}\" \"${b[@]}\")",
		},
		{
			name:     "array element length",
			platform: "linux",
			shell:    "bash",
			query:    "print the size of one element in a bash array",
			want:     "echo \"${#arr[{{index}}]}\"",
		},
		{
			name:     "remove matching array elements",
			platform: "linux",
			shell:    "bash",
			query:    "remove array elements that match a glob pattern",
			want:     "for i in \"${!arr[@]}\"; do [[ ${arr[i]} == {{pattern}} ]] && unset 'arr[i]'; done",
		},
		{
			name:     "newer file test",
			platform: "linux",
			shell:    "posix",
			query:    "test whether the first file is newer than the second",
			want:     "[ {{path1}} -nt {{path2}} ]",
		},
		{
			name:     "older file test",
			platform: "linux",
			shell:    "posix",
			query:    "test whether the first file is older than the second",
			want:     "[ {{path1}} -ot {{path2}} ]",
		},
		{
			name:     "same file test",
			platform: "linux",
			shell:    "posix",
			query:    "test whether two paths refer to the same file",
			want:     "[ {{path1}} -ef {{path2}} ]",
		},
		{
			name:     "error trap source line",
			platform: "linux",
			shell:    "bash",
			query:    "report the source file and line when a command fails",
			want:     "trap 'printf \"ERROR: %s at about %s\\n\" \"${BASH_SOURCE[1]}\" \"${BASH_LINENO[0]}\"' ERR",
		},
		{
			name:     "shell option enabled",
			platform: "linux",
			shell:    "bash",
			query:    "verify that a shell option is enabled",
			want:     "[ -o {{option}} ]",
		},
		{
			name:     "test conjunction",
			platform: "linux",
			shell:    "posix",
			query:    "combine two test expressions with the -a conjunction",
			want:     "[ -f {{path}} -a -r {{path}} ]",
		},
		{
			name:     "test disjunction",
			platform: "linux",
			shell:    "posix",
			query:    "combine two test expressions with the -o disjunction",
			want:     "[ -f {{path}} -o -d {{path}} ]",
		},
		{
			name:     "glob ignore patterns",
			platform: "linux",
			shell:    "bash",
			query:    "skip filenames during shell wildcard expansion",
			want:     "GLOBIGNORE='{{pattern}}:{{pattern}}'",
		},
		{
			name:     "vault policy write",
			platform: "linux",
			shell:    "bash",
			query:    "create or update a HashiCorp Vault policy from stdin",
			want:     "vault policy write {{name}} - <<EOF",
		},
		{
			name:     "vault policy list",
			platform: "linux",
			shell:    "bash",
			query:    "list HashiCorp Vault policy names",
			want:     "vault policies",
		},
		{
			name:     "vault token create",
			platform: "linux",
			shell:    "bash",
			query:    "create a HashiCorp Vault token bound to a policy",
			want:     "vault token create -policy={{policy}}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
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
