package githubapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	Owner            = "SteamClientHomebrew"
	Repo             = "Millennium"
	MaxAPIBytes      = 4 << 20   // 4 MiB
	MaxDownloadBytes = 512 << 20 // 512 MiB
)

// Token returns GITHUB_TOKEN or helpers config github_token via env already loaded by caller.
func Token() string {
	return strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
}

func client() *http.Client {
	return &http.Client{Timeout: 45 * time.Second}
}

func apiGet(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "millennium-helpers")
	req.Header.Set("Accept", "application/vnd.github+json")
	if tok := Token(); tok != "" {
		req.Header.Set("Authorization", "token "+tok)
	}
	resp, err := client().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readAllLimited(resp.Body, MaxAPIBytes)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API request failed (HTTP %d)", resp.StatusCode)
	}
	return body, nil
}

func readAllLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("response exceeds %d-byte limit", maxBytes)
	}
	return body, nil
}

type release struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}

// LatestTag returns the Millennium release tag for channel stable|beta|main.
func LatestTag(channel string) (string, error) {
	switch channel {
	case "stable", "":
		body, err := apiGet(fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", Owner, Repo))
		if err != nil {
			return "", err
		}
		var r release
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		return r.TagName, nil
	case "beta", "main":
		body, err := apiGet(fmt.Sprintf("https://api.github.com/repos/%s/%s/releases", Owner, Repo))
		if err != nil {
			return "", err
		}
		var releases []release
		if err := json.Unmarshal(body, &releases); err != nil {
			return "", err
		}
		if channel == "beta" {
			return selectBetaTag(releases)
		}
		// main: newest non-beta prerelease, else any prerelease
		for _, r := range releases {
			if r.Prerelease && !strings.Contains(strings.ToLower(r.TagName), "beta") {
				return r.TagName, nil
			}
		}
		for _, r := range releases {
			if r.Prerelease {
				return r.TagName, nil
			}
		}
		return "", fmt.Errorf("no tip-of-development prerelease found")
	default:
		return "", fmt.Errorf("invalid channel %q", channel)
	}
}

// selectBetaTag picks the newest beta-channel release. The beta channel follows
// betas and the stable releases that supersede them, so a finished release
// such as v3.7.0 wins over v3.7.0-beta.4, and the next newer beta (v3.8.0-beta.1)
// wins over that stable again. Drafts and non-beta prereleases are
// ignored. Tags are compared by semantic version, not by list order.
func selectBetaTag(releases []release) (string, error) {
	var best string
	var bestVer semver
	for _, r := range releases {
		if r.Draft {
			continue
		}
		if r.Prerelease && !strings.Contains(strings.ToLower(r.TagName), "beta") {
			continue
		}
		v, ok := parseSemver(r.TagName)
		if !ok {
			continue
		}
		if best == "" || v.compare(bestVer) > 0 {
			best, bestVer = r.TagName, v
		}
	}
	if best == "" {
		return "", fmt.Errorf("no beta or stable release found")
	}
	return best, nil
}

// semver is a parsed vMAJOR.MINOR.PATCH[-pre] tag.
type semver struct {
	core [3]int
	pre  []string
}

func parseSemver(tag string) (semver, bool) {
	var v semver
	s := strings.TrimPrefix(strings.TrimSpace(tag), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	if hasPre {
		if pre == "" {
			return v, false
		}
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

// compare follows SemVer 2.0.0 precedence: a release outranks its prereleases,
// and prerelease identifiers compare numerically when both are numbers.
func (a semver) compare(b semver) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			if a.core[i] < b.core[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		if c := comparePreIdent(a.pre[i], b.pre[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.pre) < len(b.pre):
		return -1
	case len(a.pre) > len(b.pre):
		return 1
	}
	return 0
}

func comparePreIdent(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// LinuxArchiveNames returns tarball and checksum asset names for a version (no leading v in ver).
func LinuxArchiveNames(ver string) (archive, shaFile string) {
	ver = strings.TrimPrefix(ver, "v")
	archive = fmt.Sprintf("millennium-v%s-linux-x86_64.tar.gz", ver)
	shaFile = fmt.Sprintf("millennium-v%s-linux-x86_64.sha256", ver)
	return archive, shaFile
}

// WindowsArchiveNames returns zip and checksum asset names for a version (no leading v in ver).
func WindowsArchiveNames(ver string) (archive, shaFile string) {
	ver = strings.TrimPrefix(ver, "v")
	archive = fmt.Sprintf("millennium-v%s-windows-x86_64.zip", ver)
	shaFile = fmt.Sprintf("millennium-v%s-windows-x86_64.sha256", ver)
	return archive, shaFile
}

// ReleaseDownloadURL builds a GitHub release asset URL.
func ReleaseDownloadURL(tag, asset string) string {
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	return fmt.Sprintf("https://github.com/%s/%s/releases/download/%s/%s", Owner, Repo, tag, asset)
}

// FetchFirstFieldSHA downloads a .sha256 file and returns the first whitespace-separated field.
func FetchFirstFieldSHA(shaURL string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, shaURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "millennium-helpers")
	if tok := Token(); tok != "" {
		req.Header.Set("Authorization", "token "+tok)
	}
	resp, err := client().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum download failed (HTTP %d)", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return "", fmt.Errorf("empty checksum file")
	}
	return fields[0], nil
}

// LatestCommit returns the tip SHA for owner/repo default branch commits API.
func LatestCommit(owner, repo string) (string, error) {
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	if owner == "" || repo == "" {
		return "", fmt.Errorf("owner and repo are required")
	}
	body, err := apiGet(fmt.Sprintf("https://api.github.com/repos/%s/%s/commits", owner, repo))
	if err != nil {
		return "", err
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(body, &commits); err != nil {
		return "", err
	}
	if len(commits) == 0 || commits[0].SHA == "" {
		return "", fmt.Errorf("no commits found")
	}
	return commits[0].SHA, nil
}

// CommitZipURL builds the GitHub archive zip URL for a commit.
func CommitZipURL(owner, repo, commit string) string {
	return fmt.Sprintf("https://github.com/%s/%s/archive/%s.zip", owner, repo, commit)
}

// Download writes url to destPath.
func Download(url, destPath string) error {
	return downloadWithLimit(url, destPath, MaxDownloadBytes)
}

func downloadWithLimit(url, destPath string, maxBytes int64) error {
	if maxBytes <= 0 {
		return fmt.Errorf("download limit must be positive")
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "millennium-helpers")
	if tok := Token(); tok != "" {
		req.Header.Set("Authorization", "token "+tok)
	}
	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed (HTTP %d)", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return fmt.Errorf("download exceeds %d-byte limit (Content-Length: %d)", maxBytes, resp.ContentLength)
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return copyErr
	}
	if n > maxBytes {
		_ = os.Remove(destPath)
		return fmt.Errorf("download exceeds %d-byte limit", maxBytes)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return closeErr
	}
	return nil
}
