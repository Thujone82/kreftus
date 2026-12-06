package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"
)

const (
	defaultUpdateCommitsAPI = "https://api.github.com/repos/Thujone82/kreftus/commits?sha=main&path=go/scripted&per_page=1"
	projectPageURL          = "https://kreft.us/scripted/"
	downloadX64URL          = "https://kreft.us/go/scripted/bin/win/x64/scripted.exe"
	downloadX86URL          = "https://kreft.us/go/scripted/bin/win/x86/scripted.exe"
)

// UpdateCheckResult summarizes the local build vs. the latest published commit for go/scripted.
type UpdateCheckResult struct {
	Status        string `json:"status"` // "up_to_date" | "update_available" | "dev" | "error"
	CurrentVer    string `json:"currentVersion"`
	CurrentCommit string `json:"currentCommit"`
	BuildTime     string `json:"buildTime"`
	Arch          string `json:"arch"`
	LatestCommit  string `json:"latestCommit,omitempty"`
	LatestDate    string `json:"latestDate,omitempty"`
	LatestMessage string `json:"latestMessage,omitempty"`
	DownloadURL   string `json:"downloadUrl,omitempty"`
	ProjectURL    string `json:"projectUrl,omitempty"`
	CheckedAt     string `json:"checkedAt"`
	Error         string `json:"error,omitempty"`
}

type githubCommitItem struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Date string `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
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

// evaluateUpdateStatus compares the embedded build commit against the latest remote commit and its parents.
func evaluateUpdateStatus(curCommit, curBuildTime, remoteSHA string, remoteParents []string, remoteDate string) string {
	cur := strings.TrimSpace(curCommit)
	if cur == "" || strings.EqualFold(cur, "dev") {
		return "dev"
	}
	if commitSHAMatches(cur, remoteSHA) {
		return "up_to_date"
	}
	for _, p := range remoteParents {
		if commitSHAMatches(cur, p) {
			return "up_to_date"
		}
	}
	return "update_available"
}

func checkForUpdates(apiURL string) UpdateCheckResult {
	if strings.TrimSpace(apiURL) == "" {
		apiURL = defaultUpdateCommitsAPI
	}
	res := UpdateCheckResult{
		CurrentVer:    appVersion,
		CurrentCommit: buildCommit,
		BuildTime:     buildTime,
		Arch:          runtime.GOARCH,
		DownloadURL:   downloadURLForArch(runtime.GOARCH),
		ProjectURL:    projectPageURL,
		CheckedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		res.Status = "error"
		res.Error = err.Error()
		return res
	}
	req.Header.Set("User-Agent", "Scripted/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		res.Status = "error"
		res.Error = fmt.Sprintf("request failed: %v", err)
		return res
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.Status = "error"
		res.Error = fmt.Sprintf("GitHub API returned HTTP %d", resp.StatusCode)
		return res
	}

	var items []githubCommitItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		res.Status = "error"
		res.Error = fmt.Sprintf("invalid response JSON: %v", err)
		return res
	}
	if len(items) == 0 {
		res.Status = "error"
		res.Error = "no published commits found"
		return res
	}

	latest := items[0]
	msg := strings.TrimSpace(latest.Commit.Message)
	if idx := strings.IndexAny(msg, "\r\n"); idx >= 0 {
		msg = strings.TrimSpace(msg[:idx])
	}
	parents := make([]string, 0, len(latest.Parents))
	for _, p := range latest.Parents {
		parents = append(parents, p.SHA)
	}

	res.LatestCommit = latest.SHA
	res.LatestDate = latest.Commit.Author.Date
	res.LatestMessage = msg
	res.Status = evaluateUpdateStatus(buildCommit, buildTime, latest.SHA, parents, latest.Commit.Author.Date)
	return res
}
