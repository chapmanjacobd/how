package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestChazeonNaviCheatsRecipeTricksRank covers commands harvested from
// chazeon/my-navi-cheats. Queries are written the way a reader would ask for
// the operation, using the platform a supercomputer user would have.
func TestChazeonNaviCheatsRecipeTricksRank(t *testing.T) {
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
			name:     "self-naming archive",
			platform: "linux",
			shell:    "bash",
			query:    "create a self-naming gzipped tarball of the current directory in its parent",
			want:     "tar -czf \"../$(basename \"$PWD\").tar.gz\" --exclude='*/tmp' .",
		},
		{
			name:     "extract into one top level",
			platform: "linux",
			shell:    "bash",
			query:    "extract an archive into one top-level directory named after it",
			want:     "tar -xvf {{tarball}} --one-top-level",
		},
		{
			name:     "newest directory entry",
			platform: "linux",
			shell:    "bash",
			query:    "show the newest entry in a directory",
			want:     "ls -t {{path}} | head -n 1",
		},
		{
			name:     "current user pids",
			platform: "linux",
			shell:    "bash",
			query:    "list the pids of processes owned by the current user without a header",
			want:     "ps -u \"$USER\" -o pid=",
		},
		{
			name:     "vscode remote force kill",
			platform: "linux",
			shell:    "posix",
			query:    "force kill vscode remote server processes owned by the current user",
			want:     "ps ux -u \"$USER\" | grep '{{vscode_dir}}' | grep '[n]ode' | awk '{print $2}' | xargs -r kill -9",
		},
		{
			name:     "formatted slurm queue",
			platform: "linux",
			shell:    "bash",
			query:    "show a user's slurm queue with job id partition state time node count and directory",
			want:     "squeue -u {{user}} -o \"%.10i %.9P %.8j %.2t %.10M %.6D %Z\"",
		},
		{
			name:     "queued job ids",
			platform: "linux",
			shell:    "bash",
			query:    "list queued slurm job ids for the current user",
			want:     "squeue -u \"$USER\" -h -o %i",
		},
		{
			name:     "queued job count",
			platform: "linux",
			shell:    "bash",
			query:    "count a user's queued slurm jobs",
			want:     "squeue -u {{user}} -h | wc -l",
		},
		{
			name:     "cancel all queued jobs",
			platform: "linux",
			shell:    "bash",
			query:    "cancel every queued slurm job belonging to a user",
			want:     "squeue -u {{user}} -h | awk '{print $1}' | xargs scancel",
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
