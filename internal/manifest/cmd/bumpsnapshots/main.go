// Command bumpsnapshots updates the pinned tldr and cheat snapshots in
// internal/manifest/manifest.go. It is a maintainer tool; the release build
// still uses fixed revisions and checksums.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

const (
	tldrRepo  = "tldr-pages/tldr"
	cheatRepo = "cheat/cheatsheets"
)

type snapshot struct {
	revision string
	url      string
	sha256   string
	size     int64
}

func main() {
	var (
		tldrRev  = flag.String("tldr", "", "tldr revision (default: latest)")
		cheatRev = flag.String("cheat", "", "cheat/cheatsheets revision (default: latest)")
		write    = flag.Bool("write", false, "write the updated manifest")
		path     = flag.String("path", "internal/manifest/manifest.go", "manifest path")
	)
	flag.Parse()

	client := &http.Client{Timeout: 2 * time.Minute}
	tldr, err := fetchSnapshot(client, tldrRepo, *tldrRev)
	if err != nil {
		fail(err)
	}
	cheat, err := fetchSnapshot(client, cheatRepo, *cheatRev)
	if err != nil {
		fail(err)
	}

	manifest, err := os.ReadFile(*path)
	if err != nil {
		fail(err)
	}
	updated, err := replaceSnapshots(manifest, tldr, cheat)
	if err != nil {
		fail(err)
	}
	if !*write {
		fmt.Print(string(updated))
		return
	}
	if err := os.WriteFile(*path, updated, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("updated %s\ntldr  %s\ncheat %s\n", *path, tldr.revision, cheat.revision)
}

func fetchSnapshot(client *http.Client, repo, revision string) (snapshot, error) {
	if revision == "" {
		var err error
		revision, err = latestRevision(client, repo)
		if err != nil {
			return snapshot{}, err
		}
	}
	url := fmt.Sprintf("https://codeload.github.com/%s/tar.gz/%s", repo, revision)
	resp, err := client.Get(url)
	if err != nil {
		return snapshot{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return snapshot{}, fmt.Errorf("%s: %s", url, resp.Status)
	}
	hash := sha256.New()
	size, err := io.Copy(hash, resp.Body)
	if err != nil {
		return snapshot{}, err
	}
	return snapshot{
		revision: revision,
		url:      url,
		sha256:   hex.EncodeToString(hash.Sum(nil)),
		size:     size,
	}, nil
}

func latestRevision(client *http.Client, repo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/commits?per_page=1", repo)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "how-bumpsnapshots")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&commits); err != nil {
		return "", err
	}
	if len(commits) == 0 || commits[0].SHA == "" {
		return "", fmt.Errorf("%s: no commits", url)
	}
	return commits[0].SHA, nil
}

func replaceSnapshots(manifest []byte, tldr, cheat snapshot) ([]byte, error) {
	out, err := replaceOne(manifest, "TldrSnapshot", tldr)
	if err != nil {
		return nil, err
	}
	return replaceOne(out, "CheatSnapshot", cheat)
}

func replaceOne(manifest []byte, name string, snap snapshot) ([]byte, error) {
	re := regexp.MustCompile(`(?s)var ` + name + ` = Snapshot\{.*?\n\}`)
	if !re.Match(manifest) {
		return nil, fmt.Errorf("manifest does not contain %s", name)
	}
	return re.ReplaceAll(manifest, []byte(renderSnapshot(name, snap))), nil
}

func renderSnapshot(name string, snap snapshot) string {
	return fmt.Sprintf(`var %s = Snapshot{
	Revision: %q,
	URL:      %q,
	SHA256:   %q,
	Size:     %d,
}`, name, snap.revision, snap.url, snap.sha256, snap.size)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bumpsnapshots:", err)
	os.Exit(1)
}
