package app

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/model"
	"github.com/chapmanjacobd/how/internal/xdg"
)

func TestIndexUsable(t *testing.T) {
	tests := []struct {
		name string
		idx  *index.Index
		m    *model.Model
		want bool
	}{
		{"nil index", nil, nil, false},
		{"lexical accepts a full index", &index.Index{Dim: 2}, nil, true},
		{"empty index is not usable", &index.Index{}, &model.Model{}, false},
		{"semantic index with a different dimension is not usable", &index.Index{Dim: 2}, &model.Model{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := indexUsable(tt.idx, tt.m); got != tt.want {
				t.Errorf("indexUsable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSearchReturnsIndexError(t *testing.T) {
	a := &App{
		Paths: xdg.Paths{
			ConfigHome: t.TempDir(),
			DataHome:   t.TempDir(),
			CacheHome:  t.TempDir(),
		},
		Config: config.Config{
			Model:    "custom",
			ModelDir: t.TempDir(),
			Index:    filepath.Join(t.TempDir(), "missing.idx"),
		},
		Err: io.Discard,
	}

	results, err := a.Search(context.Background(), SearchOptions{
		Query:   "list files",
		Limit:   1,
		Lexical: true,
	})
	if err == nil {
		t.Fatal("Search() error = nil, want an index error")
	}
	if !strings.Contains(err.Error(), "reference index unavailable") {
		t.Errorf("Search() error = %q, want the index failure", err)
	}
	if strings.Contains(err.Error(), "no matching command") {
		t.Errorf("Search() error = %q, want the underlying index failure", err)
	}
	if len(results) != 0 {
		t.Errorf("Search() results = %d, want 0", len(results))
	}
}
