// Package fetch downloads and verifies cached model and data files.
package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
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

// New returns a downloader with sensible defaults. The total download may take
// as long as the transfer needs, but connection setup and response headers
// must arrive promptly so a stalled server cannot hang the first run forever.
func New() *Downloader {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	return &Downloader{
		Client:    &http.Client{Transport: transport},
		UserAgent: "how/1.0",
	}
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
		if ok, err := verifyCached(dest, marker, file); err == nil && ok {
			return dest, nil
		}
	}
	if err := d.download(ctx, file, dest); err != nil {
		return "", err
	}
	if err := writeCacheMarker(marker, dest, file.SHA256); err != nil {
		return "", err
	}
	return dest, nil
}

type cacheMarker struct {
	Version int    `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time"`
}

func verifyCached(dest, marker string, file File) (bool, error) {
	info, err := os.Stat(dest)
	if err != nil {
		return false, err
	}
	if file.Size > 0 && info.Size() != file.Size {
		// A valid marker next to a truncated file would otherwise prevent the
		// model or archive from ever healing itself.
		return false, nil
	}
	if cached, ok := readCacheMarker(marker); ok &&
		cached.SHA256 == file.SHA256 &&
		cached.Size == info.Size() &&
		cached.ModTime == info.ModTime().UnixNano() {
		return true, nil
	}
	hash, err := hashFile(dest)
	if err != nil {
		return false, err
	}
	if hash != file.SHA256 {
		return false, nil
	}
	if err := writeCacheMarker(marker, dest, file.SHA256); err != nil {
		return false, err
	}
	return true, nil
}

func readCacheMarker(path string) (cacheMarker, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheMarker{}, false
	}
	var marker cacheMarker
	if err := json.Unmarshal(data, &marker); err != nil ||
		marker.Version != 1 ||
		marker.Size < 0 ||
		len(marker.SHA256) != sha256.Size*2 {
		return cacheMarker{}, false
	}
	if _, err := hex.DecodeString(marker.SHA256); err != nil {
		return cacheMarker{}, false
	}
	return marker, true
}

func writeCacheMarker(path, dest, sum string) error {
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	data, err := json.Marshal(cacheMarker{
		Version: 1,
		SHA256:  sum,
		Size:    info.Size(),
		ModTime: info.ModTime().UnixNano(),
	})
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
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
