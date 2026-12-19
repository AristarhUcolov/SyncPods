// Package update asks GitHub for the newest SyncPods release. SyncPods
// calls it only when the user presses "Check for updates"; nothing else in
// the app goes online by itself.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	// LatestURL is GitHub's API address of the newest release.
	LatestURL = "https://api.github.com/repos/AristarhUcolov/SyncPods/releases/latest"
	// ReleasesURL is the page shown when a release has no usable link.
	ReleasesURL = "https://github.com/AristarhUcolov/SyncPods/releases/latest"
	releasePage = "https://github.com/AristarhUcolov/SyncPods/releases/"
)

// Release is a published release.
type Release struct {
	Version string `json:"version"` // without the leading "v"
	URL     string `json:"url"`     // its page on GitHub
}

// Latest fetches the newest release from url (LatestURL outside tests).
// userAgent names the client, as GitHub's API asks; it carries nothing
// about the user.
func Latest(ctx context.Context, c *http.Client, url, userAgent string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("update: GitHub answered %s", resp.Status)
	}
	var body struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return Release{}, fmt.Errorf("update: %w", err)
	}
	v := strings.TrimPrefix(body.Tag, "v")
	if _, ok := parse(v); !ok {
		return Release{}, fmt.Errorf("update: unexpected release tag %q", body.Tag)
	}
	// Only ever send the user to this project's release pages.
	link := body.URL
	if !strings.HasPrefix(link, releasePage) {
		link = ReleasesURL
	}
	return Release{Version: v, URL: link}, nil
}

// Newer reports whether version a is newer than b. Versions are
// major.minor.patch with an optional "v" prefix; whatever follows the
// numbers ("-beta", or "-3-gabc123" from git describe) is ignored. A
// version that doesn't parse is never newer, and any release is newer than
// a build whose version doesn't parse (a development build).
func Newer(a, b string) bool {
	x, ok := parse(a)
	if !ok {
		return false
	}
	y, ok := parse(b)
	if !ok {
		return true
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if v == "" || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
