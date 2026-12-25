// Package updatecheck discovers Bonghos releases without the GitHub API.
// The unauthenticated API allows only 60 requests/hour/IP, which a panel
// behind a shared address exhausts quickly; the public releases Atom feed
// and expanded-assets pages carry the same tags, notes, and asset names
// with no API quota. Results are cached and revalidated with ETag.
package updatecheck

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const repoURL = "https://github.com/Chansovisoth/Bonghos"

// FeedURL and AssetsURL are replaceable in tests.
var FeedURL = repoURL + "/releases.atom"

var AssetsURL = func(tag string) string {
	return repoURL + "/releases/expanded_assets/" + url.PathEscape(tag)
}

type Release struct {
	Tag        string
	Body       string // plain-text release notes
	Prerelease bool
	HTMLURL    string
	Assets     []string
}

var cache struct {
	sync.Mutex
	etag      string
	releases  []Release
	fetchedAt time.Time
}

const cacheFresh = 10 * time.Minute

func get(ctx context.Context, version, target, etag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonghos/"+version)
	req.Header.Set("Accept", "application/atom+xml, text/html")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	return (&http.Client{Timeout: 30 * time.Second}).Do(req)
}

// Fetch returns recent releases, newest first, from the Atom feed.
// Callers get a copy: the cached slice is shared by later checks in the
// same process, so filtering or mutating a result must not corrupt it.
func Fetch(ctx context.Context, version string) ([]Release, error) {
	cache.Lock()
	defer cache.Unlock()
	if cache.releases != nil && time.Since(cache.fetchedAt) < cacheFresh {
		return slices.Clone(cache.releases), nil
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		res, err := get(ctx, version, FeedURL, cache.etag)
		if err != nil {
			lastErr = err
			continue
		}
		if res.StatusCode == http.StatusNotModified && cache.releases != nil {
			res.Body.Close()
			cache.fetchedAt = time.Now()
			return slices.Clone(cache.releases), nil
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			if res.StatusCode >= 500 {
				lastErr = errors.New("release check failed: " + res.Status)
				continue
			}
			if cache.releases != nil {
				return slices.Clone(cache.releases), nil
			}
			return nil, errors.New("release check failed: " + res.Status)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > 4<<20 {
			return nil, errors.New("release check response is too large")
		}
		list, err := ParseAtom(data)
		if err != nil {
			return nil, err
		}
		cache.etag = res.Header.Get("ETag")
		cache.releases = list
		cache.fetchedAt = time.Now()
		return slices.Clone(list), nil
	}
	if cache.releases != nil {
		return slices.Clone(cache.releases), nil
	}
	return nil, lastErr
}

type atomFeed struct {
	Entries []struct {
		Links []struct {
			Rel  string `xml:"rel,attr"`
			Href string `xml:"href,attr"`
		} `xml:"link"`
		Content string `xml:"content"`
	} `xml:"entry"`
}

var tagPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$`)

// ParseAtom extracts releases from the GitHub releases feed. The feed has
// no prerelease flag, so prerelease is derived from the semver tag, which
// matches how Bonghos tags candidates (vX.Y.Z-rc.N).
func ParseAtom(data []byte) ([]Release, error) {
	var feed atomFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("could not read the release feed: %w", err)
	}
	var list []Release
	for _, entry := range feed.Entries {
		link := ""
		for _, l := range entry.Links {
			if l.Rel == "alternate" || link == "" {
				link = l.Href
			}
		}
		tag := link[strings.LastIndex(link, "/")+1:]
		if unescaped, err := url.PathUnescape(tag); err == nil {
			tag = unescaped
		}
		if !tagPattern.MatchString(tag) || !semver.IsValid(tag) {
			continue
		}
		list = append(list, Release{
			Tag:        tag,
			Body:       htmlToText(entry.Content),
			Prerelease: semver.Prerelease(tag) != "",
			HTMLURL:    link,
		})
	}
	sort.Slice(list, func(i, j int) bool { return semver.Compare(list[i].Tag, list[j].Tag) > 0 })
	return list, nil
}

var (
	blockTag = regexp.MustCompile(`(?i)</(p|li|h[1-6]|tr|div|ul|ol)>|<br\s*/?>`)
	anyTag   = regexp.MustCompile(`<[^>]+>`)
	blankRun = regexp.MustCompile(`\n{3,}`)
)

func htmlToText(s string) string {
	s = blockTag.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(blankRun.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// Select picks the newest release on the channel that is a strict upgrade
// from current. Stable excludes prereleases; prerelease includes both, so
// rc installs move to the matching stable. Never downgrades.
func Select(list []Release, current, channel string) (Release, bool) {
	var best Release
	found := false
	for _, release := range list {
		if !semver.IsValid(release.Tag) {
			continue
		}
		if channel != "prerelease" && (release.Prerelease || semver.Prerelease(release.Tag) != "") {
			continue
		}
		if semver.Compare(release.Tag, current) <= 0 {
			continue
		}
		if !found || semver.Compare(release.Tag, best.Tag) > 0 {
			best, found = release, true
		}
	}
	return best, found
}

var assetHref = regexp.MustCompile(`href="[^"]*/releases/download/[^"/]+/([^"]+)"`)

// HasAsset reports whether the release publishes the named asset, using
// the expanded-assets page instead of the API.
func HasAsset(ctx context.Context, version, tag, name string) (bool, error) {
	res, err := get(ctx, version, AssetsURL(tag), "")
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, errors.New("release asset check failed: " + res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil {
		return false, err
	}
	for _, match := range assetHref.FindAllSubmatch(data, -1) {
		asset := string(match[1])
		if unescaped, err := url.PathUnescape(asset); err == nil {
			asset = unescaped
		}
		if asset == name {
			return true, nil
		}
	}
	return false, nil
}
