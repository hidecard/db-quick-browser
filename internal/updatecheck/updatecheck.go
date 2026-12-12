// Package updatecheck checks GitHub Releases for a newer version.
// It sends exactly one unauthenticated GET to the GitHub API (no
// telemetry, no identifiers beyond the User-Agent), never downloads
// or installs anything, and fails quietly at the app layer.
package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/version"
)

const DefaultURL = "https://api.github.com/repos/hidecard/db-quick-browser/releases/latest"

// Client is testable via URL/HTTPClient overrides.
type Client struct {
	URL        string
	Current    string
	HTTPClient *http.Client
}

type release struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// ParseSemver parses v1.2.3 / 1.2.3[-pre][+build] into comparable parts.
func ParseSemver(raw string) ([3]int, string, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "v"))
	if i := strings.Index(s, "+"); i >= 0 {
		s = s[:i]
	}
	pre := ""
	if i := strings.Index(s, "-"); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return [3]int{}, "", false
	}
	var out [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}, "", false
		}
		out[i] = n
	}
	return out, pre, true
}

// CompareSemver returns -1/0/1 for a<b / a==b / a>b. A release beats
// its prereleases (1.0.0 > 1.0.0-beta). Unparseable versions compare
// equal so a malformed tag never triggers a bogus update prompt.
func CompareSemver(a, b string) int {
	av, apre, aok := ParseSemver(a)
	bv, bpre, bok := ParseSemver(b)
	if !aok || !bok {
		return 0
	}
	for i := 0; i < 3; i++ {
		if av[i] != bv[i] {
			if av[i] < bv[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

// Check fetches the latest release and compares it with Current.
func (c *Client) Check(ctx context.Context) (model.UpdateInfo, error) {
	current := c.Current
	if current == "" {
		current = version.Current
	}
	url := c.URL
	if url == "" {
		url = DefaultURL
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "db-quick-browser/"+current)
	resp, err := httpClient.Do(req)
	if err != nil {
		return model.UpdateInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return model.UpdateInfo{}, fmt.Errorf("GitHub releases check returned %s", resp.Status)
	}
	var rel release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return model.UpdateInfo{}, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	info := model.UpdateInfo{
		CurrentVersion: current,
		LatestVersion:  latest,
		ReleaseURL:     rel.HTMLURL,
		DownloadURL:    rel.HTMLURL,
		ReleaseName:    rel.Name,
		PublishedAt:    rel.PublishedAt,
		Checked:        true,
	}
	if latest == "" {
		info.Message = "No published release found."
		return info, nil
	}
	info.UpdateAvailable = CompareSemver(latest, current) > 0
	if info.UpdateAvailable {
		info.Message = "Version " + latest + " is available (you have " + current + ")."
	} else {
		info.Message = "You are on the latest version (" + current + ")."
	}
	return info, nil
}
