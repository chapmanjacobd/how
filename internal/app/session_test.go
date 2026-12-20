package app

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
)

func TestResolveLimit(t *testing.T) {
	a := &App{Config: config.Config{Results: 5}}
	tests := []struct {
		name      string
		requested int
		want      int
		wantErr   bool
	}{
		{"zero uses configured default", 0, 5, false},
		{"explicit count wins", 3, 3, false},
		{"largest allowed", config.MaxResults, config.MaxResults, false},
		{"negative rejected", -1, 0, true},
		{"above maximum rejected", config.MaxResults + 1, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := a.resolveLimit(tt.requested)
			if (err != nil) != tt.wantErr {
				t.Fatalf("resolveLimit(%d) error = %v, wantErr %v", tt.requested, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("resolveLimit(%d) = %d, want %d", tt.requested, got, tt.want)
			}
		})
	}
}
