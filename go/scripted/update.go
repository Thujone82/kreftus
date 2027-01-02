package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultVersionManifestURL = "https://kreft.us/go/scripted/version.json"
	defaultUpdateCommitsAPI   = "https://api.github.com/repos/Thujone82/kreftus/commits?sha=main&path=go/scripted&per_page=1"
	projectPageURL            = "https://kreft.us/scripted/"
	downloadX64URL            = "https://kreft.us/go/scripted/bin/win/x64/scripted.exe"
	downloadX86URL            = "https://kreft.us/go/scripted/bin/win/x86/scripted.exe"
)

// UpdateCheckResult summarizes the local build vs. the latest published release of Scripted.
type UpdateCheckResult struct {
	Status        string `json:"status"` // "up_to_date" | "update_available" | "dev" | "error"
	CurrentVer    string `json:"currentVersion"`
	CurrentCommit string `json:"currentCommit"`
	BuildTime     string `json:"buildTime"`
	Arch          string `json:"arch"`
	LatestVer     string `json:"latestVersion,omitempty"`
	LatestCommit  string `json:"latestCommit,omitempty"`
	LatestDate    string `json:"latestDate,omitempty"`
	LatestMessage string   `json:"latestMessage,omitempty"`
	LatestSHA256  string   `json:"latestSha256,omitempty"`
	ReleaseNotes  []string `json:"releaseNotes,omitempty"`
	CanSelfUpdate bool     `json:"canSelfUpdate"`
	DownloadURL   string `json:"downloadUrl,omitempty"`
	ProjectURL    string `json:"projectUrl,omitempty"`
	CheckedAt     string `json:"checkedAt"`
	Error         string `json:"error,omitempty"`
}

type versionManifest struct {
	Version      string            `json:"version"`
	BuildTime    string            `json:"buildTime"`
	Commit       string            `json:"commit"`
	SHA256       map[string]string `json:"sha256,omitempty"`
	ReleaseNotes []string          `json:"releaseNotes,omitempty"`
}

type githubCommitItem struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Date string `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

func downloadURLForArch(arch string) string {
	if arch == "386" {
		return downloadX86URL
	}
	return downloadX64URL
}

func commitSHAMatches(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" || a == "dev" || b == "dev" {
		return false
	}
	if len(a) < 7 || len(b) < 7 {
		return a == b
	}
	return a == b || strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if v == "" {
		return out, false
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		if part == "" {
			return out, false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// compareSemver returns 1 if a > b, -1 if a < b, 0 if equal, and false if either is invalid.
func compareSemver(a, b string) (int, bool) {
	pa, okA := parseSemver(a)
	pb, okB := parseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1, true
		}
		if pa[i] < pb[i] {
			return -1, true
		}
	}
	return 0, true
}

// evaluateUpdateStatus compares local vs. published semantic version, falling back to commit SHA when remoteVer is unavailable.
func evaluateUpdateStatus(curVer, curCommit, remoteVer, remoteSHA string) string {
	cur := strings.TrimSpace(curCommit)
	isDevCommit := cur == "" || strings.EqualFold(cur, "dev")

	if cmp, ok := compareSemver(remoteVer, curVer); ok {
		if cmp > 0 {
			return "update_available"
		}
		if isDevCommit {
			return "dev"
		}
		return "up_to_date"
	}

	if isDevCommit {
		return "dev"
	}
	if commitSHAMatches(cur, remoteSHA) {
		return "up_to_date"
	}
	return "update_available"
}

func appendCacheBuster(rawURL string, ts int64) string {
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%st=%d", rawURL, sep, ts)
}

func fetchVersionManifest(manifestURL string) (versionManifest, error) {
	var m versionManifest
	client := &http.Client{Timeout: 10 * time.Second}
	reqURL := appendCacheBuster(manifestURL, time.Now().Unix())
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return m, err
	}
	req.Header.Set("User-Agent", "Scripted/"+appVersion)
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return m, fmt.Errorf("manifest request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return m, fmt.Errorf("version manifest returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return m, fmt.Errorf("invalid version manifest JSON: %v", err)
	}
	if strings.TrimSpace(m.Version) == "" {
		return m, fmt.Errorf("version manifest missing version field")
	}
	return m, nil
}

func fetchLatestCommitInfo(commitsURL string) (sha, date, msg string, err error) {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, commitsURL, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("User-Agent", "Scripted/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var items []githubCommitItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return "", "", "", fmt.Errorf("invalid response JSON: %v", err)
	}
	if len(items) == 0 {
		return "", "", "", fmt.Errorf("no published commits found")
	}

	latest := items[0]
	message := strings.TrimSpace(latest.Commit.Message)
	if idx := strings.IndexAny(message, "\r\n"); idx >= 0 {
		message = strings.TrimSpace(message[:idx])
	}
	return strings.TrimSpace(latest.SHA), strings.TrimSpace(latest.Commit.Author.Date), message, nil
}

func checkForUpdates(manifestURL string) UpdateCheckResult {
	if strings.TrimSpace(manifestURL) == "" {
		manifestURL = defaultVersionManifestURL
	}
	return checkForUpdatesWithURLs(manifestURL, defaultUpdateCommitsAPI)
}

func checkForUpdatesWithURLs(manifestURL, commitsURL string) UpdateCheckResult {
	res := UpdateCheckResult{
		CurrentVer:    appVersion,
		CurrentCommit: buildCommit,
		BuildTime:     buildTime,
		Arch:          runtime.GOARCH,
		DownloadURL:   downloadURLForArch(runtime.GOARCH),
		ProjectURL:    projectPageURL,
		CheckedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	var manifestErr error
	manifestOK := false
	if strings.TrimSpace(manifestURL) != "" {
		m, err := fetchVersionManifest(manifestURL)
		if err != nil {
			manifestErr = err
		} else {
			manifestOK = true
			res.LatestVer = strings.TrimSpace(m.Version)
			res.LatestDate = strings.TrimSpace(m.BuildTime)
			res.LatestCommit = strings.TrimSpace(m.Commit)
			if len(m.SHA256) > 0 {
				res.LatestSHA256 = strings.ToLower(strings.TrimSpace(m.SHA256[runtime.GOARCH]))
			}
			if len(m.ReleaseNotes) > 0 {
				res.ReleaseNotes = append([]string(nil), m.ReleaseNotes...)
			}
		}
	}

	var commitsErr error
	commitsOK := false
	if strings.TrimSpace(commitsURL) != "" {
		sha, date, msg, err := fetchLatestCommitInfo(commitsURL)
		if err != nil {
			commitsErr = err
		} else {
			commitsOK = true
			res.LatestMessage = msg
			if res.LatestCommit == "" {
				res.LatestCommit = sha
			}
			if res.LatestDate == "" {
				res.LatestDate = date
			}
		}
	}

	if !manifestOK && !commitsOK {
		res.Status = "error"
		if manifestErr != nil {
			res.Error = manifestErr.Error()
		} else if commitsErr != nil {
			res.Error = commitsErr.Error()
		} else {
			res.Error = "no update sources configured"
		}
		return res
	}

	res.Status = evaluateUpdateStatus(appVersion, buildCommit, res.LatestVer, res.LatestCommit)
	res.CanSelfUpdate = runtime.GOOS == "windows" && res.Status == "update_available" && res.DownloadURL != ""
	return res
}

func verifyReaderSHA256(r io.Reader, expectedHex string) (actualHex string, ok bool, err error) {
	h := sha256.New()
	if _, err = io.Copy(h, r); err != nil {
		return "", false, err
	}
	actualHex = hex.EncodeToString(h.Sum(nil))
	exp := strings.ToLower(strings.TrimSpace(expectedHex))
	if exp == "" {
		return actualHex, false, nil
	}
	return actualHex, actualHex == exp, nil
}
