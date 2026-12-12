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

func TestCacheMarkerRoundTripsCurrentMetadata(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(dest, []byte("hello, how"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("hello, how"))
	markerPath := dest + ".sha256"

	if err := writeCacheMarker(markerPath, dest, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("writeCacheMarker() error = %v", err)
	}
	marker, ok := readCacheMarker(markerPath)
	if !ok {
		t.Fatal("readCacheMarker() rejected a current marker")
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if marker.Version != 1 || marker.SHA256 != hex.EncodeToString(sum[:]) ||
		marker.Size != info.Size() || marker.ModTime != info.ModTime().UnixNano() {
		t.Errorf("marker = %+v, want current file metadata", marker)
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

func TestEnsureRedownloadsWhenCachedFileSizeDiffers(t *testing.T) {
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
	file := File{
		Name:   "data.txt",
		URL:    server.URL,
		SHA256: hex.EncodeToString(sum[:]),
		Size:   int64(len(body)),
	}
	d := New()
	path, err := d.Ensure(context.Background(), dir, file, false)
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if err := os.Truncate(path, 3); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Ensure(context.Background(), dir, file, false); err != nil {
		t.Fatalf("second Ensure() error = %v", err)
	}
	if requests.Load() != 2 {
		t.Errorf("requests = %d, want 2 after a truncated cached file", requests.Load())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(body) {
		t.Errorf("cached content = %q, want %q", got, body)
	}
}

func TestEnsureRedownloadsWhenCachedFileContentChanges(t *testing.T) {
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
	file := File{
		Name:   "data.txt",
		URL:    server.URL,
		SHA256: hex.EncodeToString(sum[:]),
		Size:   int64(len(body)),
	}
	d := New()
	path, err := d.Ensure(context.Background(), dir, file, false)
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if err := os.WriteFile(path, []byte("HELLO, HOW"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Ensure(context.Background(), dir, file, false); err != nil {
		t.Fatalf("second Ensure() error = %v", err)
	}
	if requests.Load() != 2 {
		t.Errorf("requests = %d, want 2 after same-size cached content changed", requests.Load())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(body) {
		t.Errorf("cached content = %q, want %q", got, body)
	}
}

func TestEnsureHashesLegacyAndInvalidMarkers(t *testing.T) {
	body := []byte("hello, how")
	sum := sha256.Sum256(body)
	wantSum := hex.EncodeToString(sum[:])

	for _, test := range []struct {
		name   string
		marker string
	}{
		{name: "legacy", marker: wantSum + "\n"},
		{name: "invalid", marker: "not a cache marker\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if _, err := w.Write(body); err != nil {
					t.Errorf("write body: %v", err)
				}
			}))
			defer server.Close()

			dir := t.TempDir()
			path := filepath.Join(dir, "data.txt")
			if err := os.WriteFile(path, body, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path+".sha256", []byte(test.marker), 0o644); err != nil {
				t.Fatal(err)
			}
			file := File{Name: "data.txt", URL: server.URL, SHA256: wantSum, Size: int64(len(body))}

			if _, err := New().Ensure(context.Background(), dir, file, false); err != nil {
				t.Fatalf("Ensure() error = %v", err)
			}
			if requests.Load() != 0 {
				t.Errorf("requests = %d, want 0 after hashing %s marker", requests.Load(), test.name)
			}
			if _, ok := readCacheMarker(path + ".sha256"); !ok {
				t.Errorf("%s marker was not replaced with metadata", test.name)
			}
		})
	}
}

func TestNewConfiguresResponseHeaderTimeout(t *testing.T) {
	transport, ok := New().Client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Client.Transport = %T, want *http.Transport", New().Client.Transport)
	}
	if transport.ResponseHeaderTimeout <= 0 {
		t.Errorf("ResponseHeaderTimeout = %v, want a positive timeout", transport.ResponseHeaderTimeout)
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
