// Package update checks the app's GitHub releases for a newer version.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// RepoOwner and RepoName identify the GitHub repository releases come from.
	RepoOwner = "KaiSingL"
	RepoName  = "file_explorer"
	// APIBase is GitHub's public REST API.
	APIBase = "https://api.github.com"
)

// Release is a newer GitHub release than the running app.
type Release struct {
	Tag     string
	Version string
	URL     string
}

// Client checks GitHub releases. A nil HTTP client or APIBase uses a short
// timeout client and GitHub's public API.
type Client struct {
	HTTP    *http.Client
	APIBase string
}

// NewClient returns a release checker with a bounded request timeout.
func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 8 * time.Second}, APIBase: APIBase}
}

// Latest returns the latest stable GitHub release when it is newer than
// current. It returns nil without an error when the app is up to date or the
// latest release is a draft or prerelease.
func (c *Client) Latest(ctx context.Context, owner, repo, current string) (*Release, error) {
	if _, ok := parseVersion(current); !ok {
		return nil, fmt.Errorf("invalid current version %q", current)
	}
	if c == nil {
		c = NewClient()
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 8 * time.Second}
	}
	base := strings.TrimRight(c.APIBase, "/")
	if base == "" {
		base = APIBase
	}
	endpoint := base + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "File View/"+strings.TrimPrefix(strings.TrimSpace(current), "v"))

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases: %s", resp.Status)
	}
	var body struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	if body.Draft || body.Prerelease {
		return nil, nil
	}
	if body.TagName == "" {
		return nil, fmt.Errorf("github release has no tag")
	}
	newer, err := IsNewer(current, body.TagName)
	if err != nil {
		return nil, err
	}
	if !newer {
		return nil, nil
	}
	releaseURL := strings.TrimSpace(body.HTMLURL)
	if parsed, err := url.Parse(releaseURL); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		releaseURL = "https://github.com/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/releases/tag/" + url.PathEscape(body.TagName)
	}
	return &Release{Tag: body.TagName, Version: strings.TrimPrefix(body.TagName, "v"), URL: releaseURL}, nil
}

// IsNewer reports whether latest is a newer semantic version than current.
// Both may have a leading v and a prerelease suffix; build metadata is ignored.
func IsNewer(current, latest string) (bool, error) {
	cur, ok := parseVersion(current)
	if !ok {
		return false, fmt.Errorf("invalid current version %q", current)
	}
	next, ok := parseVersion(latest)
	if !ok {
		return false, fmt.Errorf("invalid release tag %q", latest)
	}
	return compareVersions(next, cur) > 0, nil
}

type version struct {
	nums [3]int
	pre  []string
}

func parseVersion(s string) (version, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return version{}, false
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var v version
	if i := strings.IndexByte(s, '-'); i >= 0 {
		if i == len(s)-1 {
			return version{}, false
		}
		v.pre = strings.Split(s[i+1:], ".")
		for _, part := range v.pre {
			if part == "" {
				return version{}, false
			}
		}
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return version{}, false
	}
	for i, part := range parts {
		if part == "" {
			return version{}, false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return version{}, false
		}
		v.nums[i] = n
	}
	return v, true
}

func compareVersions(a, b version) int {
	for i := range a.nums {
		if a.nums[i] < b.nums[i] {
			return -1
		}
		if a.nums[i] > b.nums[i] {
			return 1
		}
	}
	if len(a.pre) == 0 && len(b.pre) == 0 {
		return 0
	}
	if len(a.pre) == 0 {
		return 1
	}
	if len(b.pre) == 0 {
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, xerr := strconv.Atoi(a.pre[i])
		y, yerr := strconv.Atoi(b.pre[i])
		switch {
		case xerr == nil && yerr == nil:
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
		case xerr == nil:
			return -1
		case yerr == nil:
			return 1
		default:
			if a.pre[i] < b.pre[i] {
				return -1
			}
			if a.pre[i] > b.pre[i] {
				return 1
			}
		}
	}
	if len(a.pre) < len(b.pre) {
		return -1
	}
	if len(a.pre) > len(b.pre) {
		return 1
	}
	return 0
}
