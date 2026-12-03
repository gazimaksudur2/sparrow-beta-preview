package cdn

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"sparrowPresto/internal/cache"
	"sparrowPresto/internal/items"
)

// FetchResult is one fragment fetch outcome sent over the result channel.
type FetchResult struct {
	Slug string
	Body []byte
	Err  error
}

// Client fetches CDN fragment JSON with an LRU+TTL response cache.
type Client struct {
	httpClient *http.Client
	baseURL    string
	cache      *cache.TTLLRU
}

// NewClient builds a CDN client bound to a base URL and response cache.
func NewClient(baseURL string, responseCache *cache.TTLLRU) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		baseURL:    baseURL,
		cache:      responseCache,
	}
}

// FetchAll concurrently GETs each slug (cache-aware) using goroutines + a channel.
func (c *Client) FetchAll(ctx context.Context, slugs []string) []FetchResult {
	results := make(chan FetchResult, len(slugs))

	for _, slug := range slugs {
		slug := slug
		go func() {
			body, err := c.fetchOne(ctx, slug)
			results <- FetchResult{Slug: slug, Body: body, Err: err}
		}()
	}

	out := make([]FetchResult, 0, len(slugs))
	for i := 0; i < len(slugs); i++ {
		select {
		case <-ctx.Done():
			out = append(out, FetchResult{Err: ctx.Err()})
			for j := i + 1; j < len(slugs); j++ {
				r := <-results
				out = append(out, r)
			}
			return out
		case r := <-results:
			out = append(out, r)
		}
	}
	return out
}

func (c *Client) fetchOne(ctx context.Context, slug string) ([]byte, error) {
	if body, ok := c.cache.Get(slug); ok {
		return body, nil
	}

	url := items.URL(c.baseURL, slug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", slug, err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}

	// S3/CloudFront often returns 403 for missing objects; treat as not found.
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("CDN 404 for %s (%s)", slug, url)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("CDN status %d for %s (%s)", resp.StatusCode, slug, url)
	}

	c.cache.Set(slug, body)
	return body, nil
}
