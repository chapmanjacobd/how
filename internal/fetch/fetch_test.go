package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestEnsureDownloadsAndCaches(t *testing.T) {
	body := []byte("hello, how")
	sum := sha256.Sum256(body)
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if _, err := w.Write(body); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	file := File{Name: "data.txt", URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}
	d := New()

	path, err := d.Ensure(context.Background(), dir, file, false)
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(body) {
		t.Errorf("downloaded %q, want %q", got, body)
	}

	if _, err := d.Ensure(context.Background(), dir, file, false); err != nil {
		t.Fatalf("second Ensure() error = %v", err)
	}
	if requests.Load() != 1 {
		t.Errorf("requests = %d, want 1 (cached file should not be downloaded again)", requests.Load())
	}
}

func TestCachedDoesNotTouchNetwork(t *testing.T) {
	body := []byte("cached data")
	sum := sha256.Sum256(body)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if _, err := w.Write(body); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	file := File{Name: "data.txt", URL: server.URL, SHA256: hex.EncodeToString(sum[:])}
	d := New()
	if _, err := d.Ensure(context.Background(), dir, file, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Cached(dir, file); !ok {
		t.Fatal("Cached() = false, want true")
	}
	if requests.Load() != 1 {
		t.Errorf("requests = %d, want 1", requests.Load())
	}
}

func TestEnsureRejectsBadChecksum(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte("tampered")); err != nil {
			t.Errorf("write tampered body: %v", err)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	file := File{Name: "data.txt", URL: server.URL, SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}
	_, err := New().Ensure(context.Background(), dir, file, false)
	if err == nil {
		t.Fatal("Ensure() error = nil, want checksum mismatch")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "data.txt")); !os.IsNotExist(statErr) {
		t.Errorf("partial file was left behind: %v", statErr)
	}
}

func TestEnsureForceRedownloads(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if _, err := w.Write([]byte("data")); err != nil {
			t.Errorf("write data: %v", err)
		}
	}))
	defer server.Close()

	sum := sha256.Sum256([]byte("data"))
	file := File{Name: "data.txt", URL: server.URL, SHA256: hex.EncodeToString(sum[:])}
	dir := t.TempDir()
	d := New()
	if _, err := d.Ensure(context.Background(), dir, file, false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Ensure(context.Background(), dir, file, true); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Errorf("requests = %d, want 2", requests.Load())
	}
}
