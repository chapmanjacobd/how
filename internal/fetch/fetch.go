// Package fetch downloads and verifies cached model and data files.
package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// File describes one downloadable file.
type File struct {
	Name   string
	URL    string
	SHA256 string
	Size   int64
}

// Progress receives download progress. total may be zero when the server does
// not send a Content-Length.
type Progress func(name string, done, total int64)

// Downloader downloads files into a cache directory.
type Downloader struct {
	Client    *http.Client
	Progress  Progress
	UserAgent string
}

// New returns a downloader with sensible defaults.
func New() *Downloader {
	return &Downloader{
		Client:    &http.Client{Timeout: 0},
		UserAgent: "how/1.0",
	}
}

// Cached returns the path of an already verified file in dir. It does not
// touch the network.
func (d *Downloader) Cached(dir string, file File) (string, bool) {
	if file.Name == "" || file.SHA256 == "" {
		return "", false
	}
	dest := filepath.Join(dir, file.Name)
	if ok, err := verifyCached(dest, dest+".sha256", file.SHA256); err == nil && ok {
		return dest, true
	}
	return "", false
}

// Ensure returns the path of file in dir, downloading it when needed.
func (d *Downloader) Ensure(ctx context.Context, dir string, file File, force bool) (string, error) {
	if file.Name == "" || file.URL == "" || file.SHA256 == "" {
		return "", fmt.Errorf("invalid download description for %q", file.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, file.Name)
	marker := dest + ".sha256"

	if !force {
		if ok, err := verifyCached(dest, marker, file.SHA256); err == nil && ok {
			return dest, nil
		}
	}
	if err := d.download(ctx, file, dest); err != nil {
		return "", err
	}
	if err := os.WriteFile(marker, []byte(file.SHA256+"\n"), 0o644); err != nil {
		return "", err
	}
	return dest, nil
}

func verifyCached(dest, marker, want string) (bool, error) {
	if _, err := os.Stat(dest); err != nil {
		return false, err
	}
	if data, err := os.ReadFile(marker); err == nil {
		return strings.TrimSpace(string(data)) == want, nil
	}
	hash, err := hashFile(dest)
	if err != nil {
		return false, err
	}
	if hash != want {
		return false, nil
	}
	if err := os.WriteFile(marker, []byte(want+"\n"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func (d *Downloader) download(ctx context.Context, file File, dest string) (err error) {
	client := d.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		return err
	}
	if d.UserAgent != "" {
		req.Header.Set("User-Agent", d.UserAgent)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %s", file.URL, resp.Status)
	}

	tmp, err := os.CreateTemp(filepath.Dir(dest), ".how-download-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	hasher := sha256.New()
	total := resp.ContentLength
	if total <= 0 {
		total = file.Size
	}
	writer := io.MultiWriter(tmp, hasher)
	var done int64
	var lastReport time.Time
	progress := d.Progress
	buf := make([]byte, 128*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := writer.Write(buf[:n]); err != nil {
				_ = tmp.Close()
				return err
			}
			done += int64(n)
			if progress != nil && (lastReport.IsZero() || time.Since(lastReport) >= 150*time.Millisecond) {
				progress(file.Name, done, total)
				lastReport = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = tmp.Close()
			return readErr
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if progress != nil {
		progress(file.Name, done, total)
	}

	got := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(got, file.SHA256) {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", file.Name, got, file.SHA256)
	}
	return os.Rename(tmpName, dest)
}

func hashFile(path string) (sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
