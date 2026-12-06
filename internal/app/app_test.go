package app

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/model"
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
