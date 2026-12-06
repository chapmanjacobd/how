package compose

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestDockerPSAddsRequestedField(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		command string
		want    string
	}{
		{
			name:    "adds port",
			query:   "list all container hostnames with port",
			command: `docker ps --format '{{.Names}}'`,
			want:    "docker ps -a --format '{{.Names}}\\t{{.Ports}}'",
		},
		{
			name:    "preserves all flag",
			query:   "list all containers with status",
			command: `docker ps -a --format '{{.Names}}'`,
			want:    "docker ps -a --format '{{.Names}}\\t{{.Status}}'",
		},
		{
			name:    "adds multiple fields in query order",
			query:   "list containers with status and image",
			command: `docker ps`,
			want:    "docker ps --format '{{.Names}}\\t{{.Status}}\\t{{.Image}}'",
		},
		{
			name:    "ids replace the default name column",
			query:   "list containers with ids and status",
			command: `docker ps -a`,
			want:    "docker ps -a --format '{{.ID}}\\t{{.Status}}'",
		},
		{
			name:    "composes from an inspect based entry",
			query:   "list all container hostnames with port",
			command: `docker ps -q | xargs -r docker inspect -f '{{.Config.Hostname}}'`,
			want:    "docker ps -a --format '{{.Names}}\\t{{.Ports}}'",
		},
		{
			name:    "preserves filters",
			query:   "list containers with status",
			command: `docker ps -f name=web --format '{{.Names}}'`,
			want:    "docker ps -f name=web --format '{{.Names}}\\t{{.Status}}'",
		},
		{
			name:    "does not treat -f filter as a format flag",
			query:   "list containers with status",
			command: `docker ps -f name=web`,
			want:    "docker ps -f name=web --format '{{.Names}}\\t{{.Status}}'",
		},
		{
			name:    "adds all when the request asks for all",
			query:   "list all containers with status",
			command: `docker ps --format '{{.Names}}'`,
			want:    "docker ps -a --format '{{.Names}}\\t{{.Status}}'",
		},
		{
			name:    "adds all when the requested columns already exist",
			query:   "list all container names and ports",
			command: `docker ps --format '{{.Names}}\t{{.Ports}}'`,
			want:    "docker ps -a --format '{{.Names}}\\t{{.Ports}}'",
		},
		{
			name:    "keeps a table format",
			query:   "list containers with ports",
			command: `docker ps --format 'table {{.Names}}'`,
			want:    "docker ps --format 'table {{.Names}}\\t{{.Ports}}'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Command(tt.query, index.Entry{Command: tt.command})
			if !ok {
				t.Fatalf("Command(%q) returned no composition", tt.query)
			}
			if got != tt.want {
				t.Errorf("Command() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDockerPSLeavesRequestsAlone(t *testing.T) {
	tests := []struct {
		query   string
		command string
	}{
		{"list container names", `docker ps --format '{{.Names}}'`},
		{"list containers", `docker ps -a`},
		{"show docker logs with port", `docker logs -f {{name}}`},
		{"list docker images", `docker images`},
	}
	for _, tt := range tests {
		if got, ok := Command(tt.query, index.Entry{Command: tt.command}); ok {
			t.Errorf("Command(%q, %q) = %q, want no composition", tt.query, tt.command, got)
		}
	}
}
