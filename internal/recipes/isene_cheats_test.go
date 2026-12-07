package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestIseneCheatsRecipeTricksRank covers commands harvested from isene/cheats.
// Queries are written the way a reader would ask for the operation, not as the
// recipe description.
func TestIseneCheatsRecipeTricksRank(t *testing.T) {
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
		{
			name:     "downscale-video-540p",
			platform: "linux",
			shell:    "bash",
			query:    "downscale a video to 960x540 at 30 fps",
			want:     "ffmpeg -i {{path}} -r 30 -s 960x540 {{destination}}",
		},
		{
			name:     "duf-hide-special-devices",
			platform: "linux",
			shell:    "bash",
			query:    "duf hide special devices",
			want:     "duf --hide special",
		},
		{
			name:     "scrot-focused-window-delay",
			platform: "linux",
			shell:    "bash",
			display:  "x11",
			query:    "capture the focused window after a delay",
			want:     "scrot -u -d {{seconds}}",
		},
		{
			name:     "scrot-region-delay",
			platform: "linux",
			shell:    "bash",
			display:  "x11",
			query:    "select a screen region and capture it after a delay",
			want:     "scrot -s -d {{seconds}}",
		},
		{
			name:     "arandr-layout-editor",
			platform: "linux",
			shell:    "bash",
			display:  "x11",
			query:    "open the graphical display layout editor",
			want:     "arandr",
		},
		{
			name:     "i3-window-tree-json",
			platform: "linux",
			shell:    "bash",
			display:  "x11",
			query:    "print the i3 window tree as formatted json",
			want:     "i3-msg -t get_tree | jq",
		},
		{
			name:     "chkservice-systemd-tui",
			platform: "linux",
			shell:    "bash",
			query:    "browse systemd services with chkservice",
			want:     "chkservice",
		},
		{
			name:     "blurred-wallpaper-batch",
			platform: "linux",
			shell:    "posix",
			query:    "create blurred wallpaper backgrounds from every image in the current directory",
			want:     `mkdir -p blurrybackgrounds && find . -maxdepth 1 -type f \( -iname '*.jpg' -o -iname '*.png' \) -exec sh -c 'for i do magick "$i" -quality 75 -strip -auto-orient -resize 4x4 -resize "1920x1080!" "blurrybackgrounds/$(uuidgen).jpg"; done' sh {} +`,
		},
		{
			name:     "sc-spreadsheet",
			platform: "linux",
			shell:    "bash",
			query:    "open the sc spreadsheet in the terminal",
			want:     "sc",
		},
		{
			name:     "saidar-system-statistics",
			platform: "linux",
			shell:    "bash",
			query:    "show live system statistics in a terminal",
			want:     "saidar",
		},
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
