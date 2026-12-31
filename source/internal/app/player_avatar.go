package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/game"
)

const maxPlayerAvatarBytes = 512 * 1024
const hytaleAvatarSize = 256

var (
	playerNameRE        = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
	playerAvatarBaseURL = "https://minotar.net/helm"
	hytaleAvatarBaseURL = "https://hyvatar.io/render"
	playerAvatarClient  = newPlayerAvatarClient()
)

func newPlayerAvatarClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		// The avatar endpoint is fixed. Refusing redirects prevents a remote
		// service from turning this server-side fetch into an internal-network
		// request while still allowing the original public endpoint.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (a *App) handlePlayerAvatar(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	username := strings.TrimSpace(query.Get("username"))
	var body []byte
	var err error
	switch query.Get("game") {
	case game.Hytale:
		if !game.HytaleUsername(username) {
			writeErr(w, http.StatusBadRequest, errors.New("invalid Hytale username"))
			return
		}
		body, err = a.avatars.get(r.Context(), "hytale/"+username, func(ctx context.Context) ([]byte, error) {
			return fetchHytaleAvatar(ctx, username)
		})
	case "", game.VanillaJava, game.PaperJava, game.ModdedJava:
		if username == "" {
			username = "MHF_Steve"
		}
		if !playerNameRE.MatchString(username) {
			writeErr(w, http.StatusBadRequest, errors.New("invalid player username"))
			return
		}
		size := playerAvatarSize(query.Get("size"))
		body, err = a.avatars.get(r.Context(), fmt.Sprintf("java/%s/%d", username, size),
			func(ctx context.Context) ([]byte, error) { return fetchPlayerAvatar(ctx, username, size) })
	default:
		writeErr(w, http.StatusBadRequest, errors.New("unsupported avatar game"))
		return
	}
	if err != nil {
		w.Header().Set("Cache-Control", "private, max-age=30")
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func playerAvatarSize(raw string) int {
	size := 64
	if parsed, err := strconv.Atoi(raw); err == nil {
		size = parsed
	}
	if size < 16 {
		return 16
	}
	if size > 128 {
		return 128
	}
	return size
}

func fetchPlayerAvatar(ctx context.Context, username string, size int) ([]byte, error) {
	endpoint := fmt.Sprintf("%s/%s/%d.png", strings.TrimRight(playerAvatarBaseURL, "/"), url.PathEscape(username), size)
	return fetchAvatarPNG(ctx, endpoint)
}

func fetchHytaleAvatar(ctx context.Context, username string) ([]byte, error) {
	endpoint := fmt.Sprintf("%s/%s?size=%d&rotate=45", hytaleAvatarBaseURL, url.PathEscape(username), hytaleAvatarSize)
	data, err := fetchAvatarPNG(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != hytaleAvatarSize || cfg.Height != hytaleAvatarSize {
		return nil, errors.New("invalid Hytale avatar dimensions")
	}
	return data, nil
}

type avatarEntry struct {
	data    []byte
	err     error
	expires time.Time
}

// avatarCache shares renders across sessions and devices, for Java
// and Hytale alike. Failures are cached briefly so a missing player
// or a down avatar service is not retried on every page load.
type avatarCache struct {
	mu      sync.Mutex
	entries map[string]avatarEntry
}

func (c *avatarCache) get(ctx context.Context, key string, fetch func(context.Context) ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	cached, ok := c.entries[key]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.data, cached.err
	}
	data, err := fetch(ctx)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		// The caller's context died, not the avatar service.
		// Caching this would fail every other user for five
		// minutes because one browser disconnected.
		return data, err
	}
	entry := avatarEntry{data: data, err: err, expires: time.Now().Add(time.Hour)}
	if err != nil {
		entry.data = nil
		entry.expires = time.Now().Add(5 * time.Minute)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]avatarEntry)
	}
	if len(c.entries) >= 256 {
		var oldest string
		for name, existing := range c.entries {
			if oldest == "" || existing.expires.Before(c.entries[oldest].expires) {
				oldest = name
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[key] = entry
	return data, err
}

func fetchAvatarPNG(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonghos/1.0 (+https://github.com/Chansovisoth/Bonghos)")
	resp, err := playerAvatarClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("player avatar service returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPlayerAvatarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPlayerAvatarBytes {
		return nil, errors.New("player avatar response too large")
	}
	if http.DetectContentType(body) != "image/png" {
		return nil, errors.New("player avatar service returned a non-PNG response")
	}
	return body, nil
}
