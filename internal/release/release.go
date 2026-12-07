// Package release finds, compares and downloads published releases.
package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"golang.org/x/mod/semver"
)

// Repository publishes the releases.
const Repository = "argus-foundry/" + brand.Name

// Valid reports whether version is a semantic version such as v1.2.3. A local
// build reports "dev", which is not one.
func Valid(version string) bool { return semver.IsValid(version) }

// Newer reports whether a is a later release than b. It is false when either
// is not a version, so an unknown build is never replaced or nagged.
func Newer(a, b string) bool { return Valid(a) && Valid(b) && semver.Compare(a, b) > 0 }

// stable reports whether version is a published vX.Y.Z tag.
func stable(version string) bool {
	return Valid(version) && semver.Canonical(version) == version && semver.Prerelease(version) == ""
}

// Source is where releases are looked up and downloaded.
type Source struct {
	// Latest is the URL that describes the newest release.
	Latest string
	// Downloads is the URL prefix of release assets, before /<tag>/<asset>.
	Downloads string
	Client    *http.Client
}

// GitHub is the project's release source.
func GitHub() Source {
	return Source{
		Latest:    "https://api.github.com/repos/" + Repository + "/releases/latest",
		Downloads: "https://github.com/" + Repository + "/releases/download",
		Client: &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) >= 5 {
				return errors.New("refused a redirect")
			}
			r.Header.Del("Referer")
			return nil
		}},
	}
}

// get sends nothing about the user or machine: only the product's name as the
// User-Agent, which GitHub requires.
func (s Source) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", brand.Name)
	res, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s answered %d", req.URL.Host, res.StatusCode)
	}
	return res.Body, nil
}

// LatestVersion returns the tag of the newest published release.
func (s Source) LatestVersion(ctx context.Context) (string, error) {
	body, err := s.get(ctx, s.Latest)
	if err != nil {
		return "", err
	}
	defer body.Close()
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&release); err != nil {
		return "", err
	}
	// The tag reaches a URL, a terminal and a page, so accept only vX.Y.Z.
	if !stable(release.Tag) {
		return "", errors.New("the latest release has no version tag")
	}
	return release.Tag, nil
}

// Download writes the release binary for the platform to dest, executable,
// after checking it against the release's checksums. It leaves no file behind
// on failure.
func (s Source) Download(ctx context.Context, version, goos, goarch, dest string) (err error) {
	asset := brand.Name + "-" + goos + "-" + goarch
	base := s.Downloads + "/" + version + "/"
	sums, err := s.get(ctx, base+"checksums.txt")
	if err != nil {
		return fmt.Errorf("checksums.txt could not be downloaded: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(sums, 1<<20))
	sums.Close()
	if err != nil {
		return err
	}
	var want string
	for line := range strings.Lines(string(raw)) {
		if fields := strings.Fields(line); len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset {
			want = fields[0]
			break
		}
	}
	if want == "" {
		return fmt.Errorf("%s has no published binary for %s/%s", version, goos, goarch)
	}
	body, err := s.get(ctx, base+asset)
	if err != nil {
		return fmt.Errorf("%s could not be downloaded: %w", asset, err)
	}
	defer body.Close()
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(dest)
		}
	}()
	digest := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, digest), body)
	if err = errors.Join(err, file.Chmod(0755), file.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != want {
		return fmt.Errorf("the checksum of %s did not match the release", asset)
	}
	return nil
}
