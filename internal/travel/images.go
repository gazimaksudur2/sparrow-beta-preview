package travel

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	imageProbeWorkers = 8
	imageProbeTimeout = 4 * time.Second
)

// ImageURLReachable reports whether imageURL responds with HTTP 200 (or 206 for ranged GET).
func ImageURLReachable(ctx context.Context, client *http.Client, imageURL string) bool {
	imageURL = strings.TrimSpace(imageURL)
	if imageURL == "" {
		return false
	}
	if client == nil {
		client = &http.Client{Timeout: imageProbeTimeout}
	}

	if statusOK(probeRequest(ctx, client, http.MethodHead, imageURL, false)) {
		return true
	}
	// Some CDNs reject HEAD; fall back to a tiny ranged GET.
	return statusOK(probeRequest(ctx, client, http.MethodGet, imageURL, true))
}

func probeRequest(ctx context.Context, client *http.Client, method, imageURL string, ranged bool) int {
	reqCtx, cancel := context.WithTimeout(ctx, imageProbeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, imageURL, nil)
	if err != nil {
		return 0
	}
	if ranged {
		req.Header.Set("Range", "bytes=0-0")
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	return resp.StatusCode
}

func statusOK(code int) bool {
	return code == http.StatusOK || code == http.StatusPartialContent
}

// FilterByReachableImages keeps listings whose final FeatureImage URL returns 200/206.
// When limit > 0, returns at most that many listings (order preserved). Empty image URLs are dropped.
func FilterByReachableImages(ctx context.Context, imageBaseURL string, listings []Listing, limit int) []Listing {
	if len(listings) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = len(listings)
	}

	probeClient := &http.Client{Timeout: imageProbeTimeout}
	type outcome struct {
		idx int
		ok  bool
	}
	outcomes := make(chan outcome, len(listings))
	sem := make(chan struct{}, imageProbeWorkers)
	var wg sync.WaitGroup

	for i, listing := range listings {
		i, listing := i, listing
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-ctx.Done():
				outcomes <- outcome{idx: i, ok: false}
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()

			img := listing.DisplayImageWithBase(imageBaseURL)
			ok := ImageURLReachable(ctx, probeClient, img)
			if !ok && img != "" {
				log.Printf("[travelapi] image skipped url=%q", img)
			}
			outcomes <- outcome{idx: i, ok: ok}
		}()
	}
	go func() {
		wg.Wait()
		close(outcomes)
	}()

	okByIdx := make([]bool, len(listings))
	checked := 0
	reachable := 0
	for o := range outcomes {
		checked++
		okByIdx[o.idx] = o.ok
		if o.ok {
			reachable++
		}
	}

	out := make([]Listing, 0, limit)
	for i, listing := range listings {
		if !okByIdx[i] {
			continue
		}
		out = append(out, listing)
		if len(out) >= limit {
			break
		}
	}
	log.Printf("[travelapi] image filter checked=%d reachable=%d kept=%d limit=%d",
		checked, reachable, len(out), limit)
	return out
}

// FilterListingsWithReachableImages filters using this client's image base URL.
func (c *Client) FilterListingsWithReachableImages(ctx context.Context, listings []Listing, limit int) []Listing {
	base := defaultImageServiceBase
	if c != nil && c.imageBase != "" {
		base = c.imageBase
	}
	return FilterByReachableImages(ctx, base, listings, limit)
}
