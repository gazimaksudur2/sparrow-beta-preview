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
func HydrateBody(ctx context.Context, body string, components []TilesComponent, client *travel.Client) (string, error) {
	if client == nil || len(components) == 0 {
		return body, nil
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
	var icons *iconAssets
	for res := range results {
		if res.Err != nil || len(res.Listings) == 0 {
			skipped++
			continue
		}
		if icons == nil {
			loaded, err := loadIconAssets()
			if err != nil {
				return "", err
			}
			icons = &loaded
		}
		cards := renderCards(res.Listings, *icons)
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
	return out, nil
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

type iconAssets struct {
	heart     string
	nextArrow string
	star      string
	thumb     string
}

func loadIconAssets() (iconAssets, error) {
	root, err := RepoRoot()
	if err != nil {
		return iconAssets{}, fmt.Errorf("find repository root for property icons: %w", err)
	}

	icons := iconAssets{}
	files := []struct {
		name string
		dest *string
	}{
		{name: "heartSVG.svg", dest: &icons.heart},
		{name: "nextArrowSVG.svg", dest: &icons.nextArrow},
		{name: "starSVG.svg", dest: &icons.star},
		{name: "thumbSVG.svg", dest: &icons.thumb},
	}
	for _, file := range files {
		path := filepath.Join(root, "static", "img", file.name)
		content, err := os.ReadFile(path)
		if err != nil {
			return iconAssets{}, fmt.Errorf("read property icon %q: %w", path, err)
		}
		*file.dest = string(content)
	}

	return icons, nil
}

func renderCards(listings []travel.Listing, icons iconAssets) string {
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
		b.WriteString(`-border"><div class="tiles-icons absolute"><button class="tiles-btn fav-icon" data-id="`)
		b.WriteString(id)
		b.WriteString(`" type="button" aria-label="Add to wishlist" aria-pressed="false" title="Add to wishlist">`)
		b.WriteString(icons.heart)
		b.WriteString(`</button></div>`)

		// Image section: photo, carousel controls, price badge, and dots.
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
		b.WriteString(`<span class="common-tile indicators pres__indicators" aria-hidden="true">`)
		for slide := 0; slide < 5; slide++ {
			class := "point"
			if slide == 0 {
				class += " current"
			}
			b.WriteString(`<span class="`)
			b.WriteString(class)
			b.WriteString(`" data-slide-index="`)
			b.WriteString(strconv.Itoa(slide))
			b.WriteString(`"></span>`)
		}
		b.WriteString(`</span>`)
		if price != "" {
			b.WriteString(`<span class="listing-price absolute text-center color-dark"><span class="price-info js-price-value">`)
			b.WriteString(price)
			b.WriteString(`</span></span>`)
		}
		b.WriteString(`</a><span class="carousel-loader" aria-hidden="true"></span>`)
		b.WriteString(`<button class="slide-arrow slide-prev" type="button" aria-label="Previous image">`)
		b.WriteString(icons.nextArrow)
		b.WriteString(`</button><button class="slide-arrow slider-next" type="button" aria-label="Next image">`)
		b.WriteString(icons.nextArrow)
		b.WriteString(`</button>`)
		b.WriteString(`</div>`)

		// Details: [stars | thumb score (n Reviews)] ... type / title / amenities / location / partner + CTA.
		b.WriteString(`<div class="pres__details js-tiles-redirect"><div class="pres__info info-area text-dark d-flex a-center">`)
		writeReviews(&b, item, icons)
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
		if ams := item.DisplayAmenities(); len(ams) > 0 {
			b.WriteString(`<ul class="ellipsis color-dark pres__amenities">`)
			for _, a := range ams {
				b.WriteString(`<li>`)
				b.WriteString(html.EscapeString(a))
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul>`)
		}
		if crumbs := item.DisplayBreadcrumb(); len(crumbs) > 0 {
			b.WriteString(`<div class="property-info text-dark property-breadcrumb"><ul class="ellipsis color-dark">`)
			for _, c := range crumbs {
				b.WriteString(`<li><span class="line-ellipsis">`)
				b.WriteString(html.EscapeString(c))
				b.WriteString(`</span></li>`)
			}
			b.WriteString(`</ul></div>`)
		}
		b.WriteString(`<div class="cta-btn-all d-flex tiles-gap a-center">`)
		writePartner(&b, item, link)
		b.WriteString(`<div class="pres__price"><a class="js-tiles-redirect" href="`)
		b.WriteString(link)
		b.WriteString(`" rel="nofollow" target="_blank"> Check Dates </a></div></div></div></div></div>`)
	}
	return b.String()
}

// writeReviews renders the star row and the guest score. Listings without
// reviews show "New", matching the static placeholder tiles.
func writeReviews(b *strings.Builder, item travel.Listing, icons iconAssets) {
	b.WriteString(`<div class="reviews pres__reviews pres__rating-review">`)
	if n := item.DisplayStars(); n > 0 {
		b.WriteString(`<span class="pres__stars" role="img" aria-label="`)
		b.WriteString(strconv.Itoa(n))
		b.WriteString(` star property">`)
		for i := 0; i < n; i++ {
			b.WriteString(icons.star)
		}
		b.WriteString(`</span><span class="pres__divider" aria-hidden="true"></span>`)
	}

	score, hasScore := item.DisplayReviewScore()
	reviews := item.DisplayReviewCount()
	likeState := "has-review"
	if !hasScore && reviews == 0 {
		likeState = "no-review"
	}
	b.WriteString(`<div class="pres__like sp-like `)
	b.WriteString(likeState)
	b.WriteString(`">`)
	b.WriteString(icons.thumb)
	b.WriteString(`</div>`)

	switch {
	case hasScore && reviews > 0:
		b.WriteString(`<span class="text-bold review-general">` + strconv.FormatFloat(score, 'f', 1, 64) + `</span>`)
		b.WriteString(`<span class="number-of-review">` + reviewCountLabel(reviews) + `</span>`)
	case reviews > 0:
		b.WriteString(`<span class="number-of-review">` + reviewCountLabel(reviews) + `</span>`)
	default:
		b.WriteString(`<span class="text-bold review-general">New</span>`)
	}
	b.WriteString(`</div>`)
}

func reviewCountLabel(n int) string {
	if n == 1 {
		return "(1 Review)"
	}
	return "(" + strconv.Itoa(n) + " Reviews)"
}

// writePartner renders the partner brand as a text wordmark (styled per brand
// in home-overrides.css). Unknown partners leave the column empty so the CTA
// stays right-aligned.
func writePartner(b *strings.Builder, item travel.Listing, link string) {
	p := item.DisplayPartner()
	if p.Key == "" {
		b.WriteString(`<div class="pres-column"></div>`)
		return
	}
	name := html.EscapeString(p.Name)
	b.WriteString(`<div class="pres-column"><a class="overflow-hidden no-underline pres__responsive-image" href="`)
	b.WriteString(link)
	b.WriteString(`" rel="nofollow" target="_blank" title="`)
	b.WriteString(name)
	b.WriteString(`"><span class="partner-logo partner-logo--`)
	b.WriteString(p.Key)
	b.WriteString(`">`)
	if p.Key == "booking" {
		b.WriteString(`Booking<span class="partner-logo__tld">.com</span>`)
	} else {
		b.WriteString(name)
	}
	b.WriteString(`</span></a></div>`)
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
