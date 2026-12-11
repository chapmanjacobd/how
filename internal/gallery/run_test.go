package gallery

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestRunQuitsWithoutSelection(t *testing.T) {
	m := newTestModel(t, Options{Width: 80, Height: 24})
	var out bytes.Buffer
	selection, err := Run(context.Background(), m, strings.NewReader("q"), &out)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if selection.OK {
		t.Errorf("Run() selection = %+v, want none", selection)
	}
	if !strings.Contains(out.String(), "\x1b[?1049h") {
		t.Error("Run() did not enter the alternate screen")
	}
}

func TestRunSelectsEnteredEntry(t *testing.T) {
	m := newTestModel(t, Options{Width: 80, Height: 24})
	var out bytes.Buffer
	selection, err := Run(context.Background(), m, strings.NewReader("\r"), &out)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !selection.OK {
		t.Fatal("Run() returned no selection")
	}
	if got, want := selection.Entry.Command, "git log --graph --oneline"; got != want {
		t.Errorf("selected command = %q, want %q", got, want)
	}
}

func TestRunCopiesWithOSC52(t *testing.T) {
	m := newTestModel(t, Options{Width: 80, Height: 24})
	var out bytes.Buffer
	if _, err := Run(context.Background(), m, strings.NewReader("cq"), &out); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	const command = "git log --graph --oneline"
	want := OSC52(command)
	if !strings.Contains(out.String(), want) {
		t.Errorf("Run() output does not contain the clipboard sequence for %q", command)
	}
	payload := strings.TrimSuffix(strings.TrimPrefix(want, "\x1b]52;c;"), "\x07")
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || string(decoded) != command {
		t.Errorf("clipboard payload = %q, want %q", decoded, command)
	}
}
