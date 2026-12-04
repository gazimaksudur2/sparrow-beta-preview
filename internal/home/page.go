package home

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"sparrowPresto/internal/travel"
)

// PageJSON is the CDN home.json subset used for SSR hydration.
type PageJSON struct {
	Head           json.RawMessage  `json:"head"`
	Body           Body             `json:"body"`
	TilesComponent []TilesComponent `json:"tiles_component"`
}

// Body holds CDN body content (unused when static body is loaded).
type Body struct {
	Content string `json:"content"`
}

// TilesComponent describes one property-tiles block on the home page.
type TilesComponent struct {
	Keyword            string `json:"keyword"`
	TilesBlockID       string `json:"tiles_block_id"`
	TilesPerPage       int    `json:"tiles_per_page"`
	TotalTiles         int    `json:"total_tiles"`
	Layout             string `json:"layout"`
	TilesComponentType string `json:"tiles_component_type"`
}

// ParseCDN unmarshals home.json bytes.
func ParseCDN(raw []byte) (*PageJSON, error) {
	var page PageJSON
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, fmt.Errorf("parse home.json: %w", err)
	}
	return &page, nil
}

// LoadStaticBody reads templates/home/body.html from disk.
func LoadStaticBody(repoRoot string) (string, error) {
	path := filepath.Join(repoRoot, "templates", "home", "body.html")
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read static home body: %w", err)
	}
	return string(b), nil
}

type blockResult struct {
	ID       string
	Listings []travel.Listing
	Err      error
}

// HydrateBody fetches TravelAPI listings for each tiles_component and injects cards.
// On per-block failure or empty listings, that block's placeholder HTML is left unchanged.
func HydrateBody(ctx context.Context, body string, components []TilesComponent, client *travel.Client) string {
	if client == nil || len(components) == 0 {
		return body
	}

	log.Printf("[home-hydrate] start blocks=%d", len(components))
	results := make(chan blockResult, len(components))
	var wg sync.WaitGroup
	for _, comp := range components {
		comp := comp
		if strings.TrimSpace(comp.TilesBlockID) == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			keyword := strings.TrimSpace(comp.Keyword)
			limit := comp.TotalTiles
			if limit < 1 {
				limit = comp.TilesPerPage
			}
			log.Printf("[home-hydrate] block start id=%q keyword=%q", comp.TilesBlockID, keyword)
			cat, err := client.GetActivities(ctx, keyword)
			if err != nil {
				log.Printf("[home-hydrate] block error id=%q keyword=%q err=%v (keeping placeholders)", comp.TilesBlockID, keyword, err)
				results <- blockResult{ID: comp.TilesBlockID, Err: err}
				return
			}
			raw := cat.Result.Listings()
			listings := client.FilterListingsWithReachableImages(ctx, raw, limit)
			if len(listings) == 0 {
				log.Printf("[home-hydrate] block empty id=%q keyword=%q result_count=%d candidates=%d (keeping placeholders)",
					comp.TilesBlockID, keyword, cat.Result.Count, len(raw))
			} else {
				log.Printf("[home-hydrate] block ok id=%q keyword=%q candidates=%d listings=%d",
					comp.TilesBlockID, keyword, len(raw), len(listings))
			}
			results <- blockResult{ID: comp.TilesBlockID, Listings: listings}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	out := body
	hydrated := 0
	skipped := 0
	for res := range results {
		if res.Err != nil || len(res.Listings) == 0 {
			skipped++
			continue
		}
		cards := renderCards(res.Listings)
		replaced, ok := injectCards(out, res.ID, cards)
		if ok {
			out = replaced
			hydrated++
			log.Printf("[home-hydrate] injected id=%q cards=%d", res.ID, len(res.Listings))
		} else {
			skipped++
			log.Printf("[home-hydrate] inject missed id=%q (block markup not found)", res.ID)
		}
	}
	log.Printf("[home-hydrate] done hydrated=%d skipped=%d", hydrated, skipped)
	return out
}

// BuildPageJSON rebuilds a page fragment JSON with overridden body content and original head.
func BuildPageJSON(cdnHome []byte, bodyHTML string) ([]byte, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(cdnHome, &raw); err != nil {
		return nil, err
	}
	bodyObj, err := json.Marshal(map[string]string{"content": bodyHTML})
	if err != nil {
		return nil, err
	}
	raw["body"] = bodyObj
	return json.Marshal(raw)
}

func renderCards(listings []travel.Listing) string {
	var b strings.Builder
	for i, item := range listings {
		id := html.EscapeString(item.DisplayID())
		title := html.EscapeString(item.DisplayTitle())
		img := html.EscapeString(item.DisplayImage())
		price := html.EscapeString(item.DisplayPrice())
		ptype := html.EscapeString(item.DisplayType())
		link := html.EscapeString(item.DisplayURL())
		domID := "dyn-" + id + "-" + strconv.Itoa(i)

		b.WriteString(`<div class="pointer tile-container js-property-tile" data-counter="`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`" data-id="`)
		b.WriteString(id)
		b.WriteString(`" data-index="`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`" id="js-item-`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`"><div class="property-tiles sp-property-card" id="js-`)
		b.WriteString(domID)
		b.WriteString(`-border"><div class="tiles-icons absolute"><div class="tiles-btn fav-icon" title="Bookmark"><svg aria-hidden="true" viewBox="0 0 512 512" width="16" height="16" xmlns="http://www.w3.org/2000/svg"><path d="M458.4 64.3C400.6 15.7 311.3 23 256 79.3 200.7 23 111.4 15.6 53.6 64.3-21.6 127.6-10.6 230.8 43 285.5l175.4 178.7c10 10.2 23.4 15.9 37.6 15.9 14.3 0 27.6-5.6 37.6-15.8L469 285.6c53.5-54.7 64.7-157.9-10.6-221.3z" fill="currentColor"></path></svg></div></div>`)
		b.WriteString(`<div class="image-section relative"><a class="pres__images js-tiles-redirect" href="`)
		b.WriteString(link)
		b.WriteString(`" rel="nofollow" target="_blank" title="`)
		b.WriteString(title)
		b.WriteString(`">`)
		if img != "" {
			b.WriteString(`<img alt="`)
			b.WriteString(title)
			b.WriteString(`" class="pres__images_img featured-image" decoding="async" loading="lazy" src="`)
			b.WriteString(img)
			b.WriteString(`"/>`)
		}
		b.WriteString(`<span class="common-tile indicators pres__indicators desktop-only"><span class="current point"></span><span class="point"></span><span class="point"></span></span>`)
		if price != "" {
			b.WriteString(`<span class="listing-price absolute text-center color-dark"><span class="price-info js-price-value">`)
			b.WriteString(price)
			b.WriteString(`</span></span>`)
		}
		b.WriteString(`</a></div><div class="pres__details js-tiles-redirect"><div class="pres__info info-area text-dark d-flex a-center">`)
		if ptype != "" {
			b.WriteString(`<span class="property-type color-dark-light pres__font-11 ellipsis">`)
			b.WriteString(ptype)
			b.WriteString(`</span>`)
		}
		b.WriteString(`</div><a class="ellipsis-1-lines property-title pres__title" href="`)
		b.WriteString(link)
		b.WriteString(`" target="_blank" title="`)
		b.WriteString(title)
		b.WriteString(`">`)
		b.WriteString(title)
		b.WriteString(`</a>`)
		if loc := html.EscapeString(item.DisplayLocation()); loc != "" {
			b.WriteString(`<div class="property-info text-dark property-breadcrumb"><ul class="ellipsis color-dark"><li><span class="line-ellipsis">`)
			b.WriteString(loc)
			b.WriteString(`</span></li></ul></div>`)
		}
		if ams := item.DisplayAmenities(); len(ams) > 0 {
			b.WriteString(`<ul class="ellipsis color-dark pres__amenities">`)
			for _, a := range ams {
				b.WriteString(`<li>`)
				b.WriteString(html.EscapeString(a))
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul>`)
		}
		b.WriteString(`<div class="cta-btn-all d-flex tiles-gap a-center"><div class="pres-column"></div><div class="pres__price"><a class="js-tiles-redirect" href="`)
		b.WriteString(link)
		b.WriteString(`" rel="nofollow" target="_blank"> View Availability </a></div></div></div></div></div>`)
	}
	return b.String()
}

// RepoRoot finds the working directory that contains templates/home/body.html.
func RepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "templates", "home", "body.html")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return wd, nil
}
