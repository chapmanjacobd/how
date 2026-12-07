package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestRyanCheleyTILRecipeTricksRank covers command-line tips harvested from
// ryancheley/til. The tests use the same platform and shell a reader would use
// when following the TIL.
func TestRyanCheleyTILRecipeTricksRank(t *testing.T) {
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
			name:     "atuin config paths",
			platform: "linux",
			shell:    "bash",
			query:    "show atuin configuration paths",
			want:     "atuin info",
		},
		{
			name:     "atuin filtered search",
			platform: "linux",
			shell:    "bash",
			query:    "open atuin search with a filter",
			want:     "atuin search -i",
		},
		{
			name:     "atuin successful commands after a time",
			platform: "linux",
			shell:    "common",
			query:    "search atuin for commands that succeeded after a time",
			want:     "atuin search --exit 0 --after",
		},
		{
			name:     "atuin stats",
			platform: "linux",
			shell:    "bash",
			query:    "show which commands I ran most this week in atuin",
			want:     "atuin stats week --filter-mode session",
		},
		{
			name:     "atuin dedup preview",
			platform: "linux",
			shell:    "bash",
			query:    "preview atuin history deduplication",
			want:     "atuin history dedup --dry-run",
		},
		{
			name:     "atuin dedup",
			platform: "linux",
			shell:    "common",
			query:    "deduplicate atuin history before a date",
			want:     "atuin history dedup --before",
		},
		{
			name:     "atuin output capture",
			platform: "linux",
			shell:    "bash",
			query:    "turn on atuin output capture",
			want:     "atuin config enable output-capture",
		},
		{
			name:     "atuin output search",
			platform: "linux",
			shell:    "bash",
			query:    "search past command output with atuin",
			want:     "atuin output search",
		},
		{
			name:     "atuin script from recent commands",
			platform: "linux",
			shell:    "bash",
			query:    "create an atuin script from the last three commands",
			want:     "atuin scripts new",
		},
		{
			name:     "atuin script list",
			platform: "linux",
			shell:    "bash",
			query:    "list saved atuin scripts",
			want:     "atuin scripts list",
		},
		{
			name:     "atuin script run",
			platform: "linux",
			shell:    "bash",
			query:    "run a saved atuin script",
			want:     "atuin scripts run",
		},
		{
			name:     "atuin agent hook",
			platform: "linux",
			shell:    "bash",
			query:    "record ai agent commands in atuin",
			want:     "atuin hook install claude-code",
		},
		{
			name:     "atuin agent mcp",
			platform: "linux",
			shell:    "bash",
			query:    "let an ai agent search atuin history using mcp",
			want:     "atuin mcp install claude-code",
		},
		{
			name:     "atuin host sync status",
			platform: "linux",
			shell:    "bash",
			query:    "show atuin host sync status",
			want:     "atuin store status",
		},
		{
			name:     "atuin fish keeps up arrow",
			platform: "linux",
			shell:    "fish",
			query:    "enable atuin in fish but keep the up arrow",
			want:     "atuin init fish --disable-up-arrow",
		},
		{
			name:     "just run",
			platform: "linux",
			shell:    "bash",
			query:    "run a recipe with just",
			want:     "just {{recipe}}",
		},
		{
			name:     "just list",
			platform: "linux",
			shell:    "bash",
			query:    "list recipes in a justfile",
			want:     "just --list",
		},
		{
			name:     "just choose",
			platform: "linux",
			shell:    "bash",
			query:    "choose a just recipe with fzf",
			want:     "just --choose",
		},
		{
			name:     "just fmt check",
			platform: "linux",
			shell:    "bash",
			query:    "check justfile formatting",
			want:     "just --fmt --check",
		},
		{
			name:     "just fmt",
			platform: "linux",
			shell:    "bash",
			query:    "format a justfile",
			want:     "just --fmt",
		},
		{
			name:     "just usage",
			platform: "linux",
			shell:    "bash",
			query:    "show the arguments a just recipe takes",
			want:     "just --usage",
		},
		{
			name:     "just groups",
			platform: "linux",
			shell:    "bash",
			query:    "list just recipe groups",
			want:     "just --groups",
		},
		{
			name:     "just group recipes",
			platform: "linux",
			shell:    "bash",
			query:    "list the recipes in a just group",
			want:     "just --list --group",
		},
		{
			name:     "just global justfile",
			platform: "linux",
			shell:    "bash",
			query:    "run a recipe from the global justfile",
			want:     "just --global-justfile",
		},
		{
			name:     "git partial stage",
			platform: "linux",
			shell:    "bash",
			query:    "stage only part of a file in git",
			want:     "git add -p",
		},
		{
			name:     "git edit commit message",
			platform: "linux",
			shell:    "bash",
			query:    "edit a git commit message in the editor",
			want:     "git commit -e -m",
		},
		{
			name:     "gh render markdown",
			platform: "linux",
			shell:    "bash",
			query:    "render a markdown file as github flavored markdown",
			want:     "gh api markdown -F mode=gfm",
		},
		{
			name:     "gh delete branch on merge",
			platform: "linux",
			shell:    "bash",
			query:    "enable automatic branch deletion after merge on github",
			want:     "delete_branch_on_merge=true",
		},
		{
			name:     "gh delete branch on merge all repos",
			platform: "linux",
			shell:    "bash",
			query:    "enable automatic branch deletion for all github repositories",
			want:     "gh repo list --no-archived",
		},
		{
			name:     "gh add server ssh key",
			platform: "linux",
			shell:    "bash",
			query:    "add a server ssh key to github",
			want:     "gh ssh-key add",
		},
		{
			name:     "pip require virtualenv",
			platform: "linux",
			shell:    "bash",
			query:    "require a virtual environment for pip",
			want:     "pip config set global.require-virtualenv True",
		},
		{
			name:     "uv seeded venv",
			platform: "linux",
			shell:    "bash",
			query:    "create a seeded uv virtual environment",
			want:     "uv venv --seed",
		},
		{
			name:     "column table",
			platform: "linux",
			shell:    "bash",
			query:    "format a colon separated file as a table",
			want:     "column -t -s ':' -N",
		},
		{
			name:     "column passwd table",
			platform: "linux",
			shell:    "bash",
			query:    "format etc passwd as a table",
			want:     "column -t -s ':'",
		},
		{
			name:     "column json",
			platform: "linux",
			shell:    "bash",
			query:    "output a colon separated file as json with column",
			want:     "column -J -s ':' -N",
		},
		{
			name:     "column passwd json",
			platform: "linux",
			shell:    "bash",
			query:    "output etc passwd as json",
			want:     "column -J -s ':'",
		},
		{
			name:     "github actions step output",
			platform: "linux",
			shell:    "bash",
			query:    "set a step output for a later github actions step",
			want:     `echo '{{name}}={{value}}' >> "$GITHUB_OUTPUT"`,
		},
		{
			name:     "markdown note with slug",
			platform: "linux",
			shell:    "bash",
			query:    "create a titled markdown note with a hyphenated filename in a directory",
			want:     "mkdir -p {{dir}} && echo '# {{title}}'",
		},
		{
			name:     "django apply migrations",
			platform: "linux",
			shell:    "bash",
			query:    "apply all pending django database migrations",
			want:     "python manage.py migrate",
		},
		{
			name:     "django list app migrations",
			platform: "linux",
			shell:    "bash",
			query:    "list django migrations for an app and show which are applied",
			want:     "python manage.py showmigrations {{app}}",
		},
		{
			name:     "django print migration sql",
			platform: "linux",
			shell:    "bash",
			query:    "print the sql a django migration will run",
			want:     "python manage.py sqlmigrate {{app}} {{migration}}",
		},
		{
			name:     "django print reverse migration sql",
			platform: "linux",
			shell:    "bash",
			query:    "print the sql that reverses a django migration",
			want:     "python manage.py sqlmigrate {{app}} {{migration}} --backwards",
		},
		{
			name:     "django fake one migration",
			platform: "linux",
			shell:    "bash",
			query:    "record a django migration as applied without running its sql",
			want:     "python manage.py migrate --fake {{app}} {{migration}}",
		},
		{
			name:     "django unapply app migrations",
			platform: "linux",
			shell:    "bash",
			query:    "unapply every django migration for an app",
			want:     "python manage.py migrate {{app}} zero",
		},
		{
			name:     "uv run remote script",
			platform: "linux",
			shell:    "bash",
			query:    "run a remote python script from a url with uv",
			want:     "uv run {{url}}",
		},
		{
			name:     "gh delete branch on merge updated year",
			platform: "linux",
			shell:    "bash",
			query:    "enable automatic branch deletion for github repositories updated this year",
			want:     "--jq '.[] | select(.updatedAt",
		},
		{
			name:     "gh install pinned extension",
			platform: "linux",
			shell:    "bash",
			query:    "install a github cli extension at a pinned release tag",
			want:     "gh extension install {{owner}}/{{repo}} --pin {{version}}",
		},
		{
			name:     "atuin stats natural language period",
			platform: "linux",
			shell:    "bash",
			query:    "summarize atuin command usage for a natural language period",
			want:     "atuin stats {{period}}",
		},
		{
			name:     "atuin host id to hostname",
			platform: "linux",
			shell:    "fish",
			query:    "map the atuin host uuid to the machine hostname in fish",
			want:     "cat ~/.local/share/atuin/host_id",
		},
		{
			name:     "datasette render page",
			platform: "linux",
			shell:    "bash",
			query:    "render one page from a local datasette database to stdout",
			want:     "datasette {{database}} --get {{path}}",
		},
		{
			name:     "puppeteer fixed viewport screenshot",
			platform: "linux",
			shell:    "bash",
			query:    "screenshot an html file at a fixed viewport with puppeteer",
			want:     "puppeteer screenshot {{path}} --viewport",
		},
		{
			name:     "ccusage model breakdown",
			platform: "linux",
			shell:    "bash",
			query:    "show claude code token usage per model with ccusage",
			want:     "npx ccusage@latest {{period}} --breakdown",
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
