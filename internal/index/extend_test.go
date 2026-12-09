package index

import (
	"math"
	"testing"
)

func TestExtendAddsLexicalAndSemanticEntries(t *testing.T) {
	baseEntries := []Entry{
		{Title: "build", Description: "Build the project", Command: "make build"},
	}
	extraEntries := []Entry{
		{Title: "deploy", Description: "Deploy the project", Command: "make deploy", Project: true},
	}
	embedder := fakeEmbedder{dim: 2, vecs: map[string][]float32{
		embeddingText(baseEntries[0]):  {1, 0},
		embeddingText(extraEntries[0]): {0, 1},
	}}
	base, err := Build(baseEntries, embedder, "test")
	if err != nil {
		t.Fatal(err)
	}

	extended, err := Extend(base, extraEntries, embedder)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := extended.Count(), 2; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}
	if got := extended.Entries[1].Command; got != "make deploy" {
		t.Errorf("added command = %q, want make deploy", got)
	}
	if got := extended.Similarity([]float32{0, 1}, 1); math.Abs(got-1) > 1e-6 {
		t.Errorf("Similarity(deploy) = %v, want 1", got)
	}
}

func TestExtendReplacesAnExistingCommand(t *testing.T) {
	baseEntries := []Entry{
		{Title: "built in", Description: "Built-in deploy", Command: "make deploy {{environment}}"},
		{Title: "build", Description: "Build the project", Command: "make build"},
	}
	extraEntries := []Entry{
		{Title: "project", Description: "Project deploy", Command: "make deploy {{env}}", Project: true},
	}
	base, err := Build(baseEntries, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}

	extended, err := Extend(base, extraEntries, fakeEmbedder{dim: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := extended.Count(), 2; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}
	if got := extended.Entries[0].Title; got != "build" {
		t.Errorf("first entry = %q, want the untouched build entry", got)
	}
	if got := extended.Entries[1].Title; got != "project" {
		t.Errorf("second entry = %q, want the project replacement", got)
	}
}

func TestExtendReplacementPreservesApplicabilityMetadata(t *testing.T) {
	base, err := Build([]Entry{{
		Title:         "built in",
		Description:   "Built-in copy",
		Command:       "copy {{path/to/source}}",
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "x11",
		Source:        "built-in",
	}}, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}

	extended, err := Extend(base, []Entry{{
		Title:         "project",
		Description:   "Project copy",
		Command:       "copy {{source}}",
		Platform:      "windows",
		Shell:         "powershell",
		DisplayServer: "windows",
		Source:        "project",
		Project:       true,
	}}, fakeEmbedder{dim: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(extended.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(extended.Entries))
	}
	entry := extended.Entries[0]
	if entry.Title != "project" || entry.Description != "Project copy" || !entry.Project {
		t.Errorf("replacement presentation = %+v, want project metadata", entry)
	}
	if entry.Platform != "windows,linux" ||
		entry.Shell != "powershell,bash" ||
		entry.DisplayServer != "windows,x11" {
		t.Errorf("replacement applicability = %+v, want both entries' environments", entry)
	}
	if entry.Source != "project; built-in" {
		t.Errorf("replacement source = %q, want both sources", entry.Source)
	}
}

func TestExtendWithoutModelKeepsEntriesLexical(t *testing.T) {
	base, err := Build([]Entry{{Title: "build", Description: "Build", Command: "make build"}}, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}
	extended, err := Extend(base, []Entry{{Title: "deploy", Description: "Deploy", Command: "make deploy"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := extended.Count(), 2; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}
}

func TestExtendRejectsModelDimensionMismatch(t *testing.T) {
	base, err := Build([]Entry{{Title: "build", Command: "make build"}}, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Extend(base, []Entry{{Title: "deploy", Command: "make deploy"}}, fakeEmbedder{dim: 3})
	if err == nil {
		t.Fatal("Extend() error = nil, want a dimension error")
	}
}
