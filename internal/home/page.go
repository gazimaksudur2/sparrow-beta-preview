package home

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/url"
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

// Body holds the upstream page HTML.
type Body struct {
	Content string `json:"content"`
}

// TilesComponent describes one property-tiles block on the home page.
type TilesComponent struct {
	Keyword            string `json:"keyword"`
	PropertyTypeID     string `json:"pt"`
	TilesBlockID       string `json:"tiles_block_id"`
	TilesPerPage       int    `json:"tiles_per_page"`
	TotalTiles         int    `json:"total_tiles"`
	Layout             string `json:"layout"`
	TilesComponentType string `json:"tiles_component_type"`
	LinkToDetails      bool   `json:"-"`
}

// ParseCDN unmarshals home.json bytes.
func ParseCDN(raw []byte) (*PageJSON, error) {
	var page PageJSON
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, fmt.Errorf("parse home.json: %w", err)
	}
	return &page, nil
}

type blockResult struct {
	Component TilesComponent
	Listings  []travel.Listing
	Err       error
}

// HydrateBody renders TravelAPI listings into property blocks when available.
func HydrateBody(ctx context.Context, body string, components []TilesComponent, client *travel.Client) (string, error) {
	out := body
	propertyComponents := propertyTileComponents(components)
	if len(propertyComponents) == 0 {
		return out, nil
	}
	if client == nil {
		return "", fmt.Errorf("home TravelAPI client is nil")
	}

	tilesTemplate, err := loadTilesTemplate()
	if err != nil {
		return "", err
	}

	log.Printf("[home-hydrate] start blocks=%d", len(propertyComponents))
	results := make(chan blockResult, len(propertyComponents))
	var wg sync.WaitGroup
	for _, comp := range propertyComponents {
		comp := comp
		wg.Add(1)
		go func() {
			defer wg.Done()
			keyword := strings.TrimSpace(comp.Keyword)
			limit := comp.TotalTiles
			if limit < 1 {
				limit = comp.TilesPerPage
			}
			log.Printf("[home-hydrate] block start id=%q keyword=%q", comp.TilesBlockID, keyword)
			query := url.Values{"limit": {strconv.Itoa(limit)}}
			if propertyTypeID := strings.TrimSpace(comp.PropertyTypeID); propertyTypeID != "" {
				query.Set("property_type", propertyTypeID)
			}
			cat, err := client.GetListings(ctx, keyword, query)
			if err != nil {
				log.Printf("[home-hydrate] block error id=%q keyword=%q err=%v (keeping upstream tiles)", comp.TilesBlockID, keyword, err)
				results <- blockResult{Component: comp, Err: err}
				return
			}
			// raw := cat.Result.Listings()
			// listings := client.FilterListingsWithReachableImages(ctx, raw, limit)
			// if len(listings) == 0 {
			// 	log.Printf("[home-hydrate] block empty id=%q keyword=%q result_count=%d candidates=%d (keeping upstream tiles)",
			// 		comp.TilesBlockID, keyword, cat.Result.Count, len(raw))
			// } else {
			// 	log.Printf("[home-hydrate] block ok id=%q keyword=%q candidates=%d listings=%d",
			// 		comp.TilesBlockID, keyword, len(raw), len(listings))
			// }
			listings := cat.Result.Listings()
			if len(listings) > limit {
				listings = listings[:limit]
			}
			log.Printf("[home-hydrate] block ok id=%q keyword=%q candidates=%d listings=%d",
				comp.TilesBlockID, keyword, len(cat.Result.Listings()), len(listings))
			results <- blockResult{Component: comp, Listings: listings}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	hydrated := 0
	skipped := 0
	for res := range results {
		if res.Err != nil || len(res.Listings) == 0 {
			skipped++
			continue
		}
		component := res.Component
		component.LinkToDetails = true
		cards, err := renderCards(tilesTemplate, component, res.Listings)
		if err != nil {
			return "", fmt.Errorf("render property tiles block %q: %w", res.Component.TilesBlockID, err)
		}
		replaced, ok := clearTileRows(out, res.Component.TilesBlockID)
		if !ok {
			skipped++
			log.Printf("[home-hydrate] clear missed id=%q (keeping upstream tiles)", res.Component.TilesBlockID)
			continue
		}
		replaced, ok = injectCards(replaced, res.Component.TilesBlockID, cards)
		if !ok {
			skipped++
			log.Printf("[home-hydrate] render missed id=%q (keeping upstream tiles)", res.Component.TilesBlockID)
			continue
		}
		out = replaced
		hydrated++
		log.Printf("[home-hydrate] rendered id=%q cards=%d", res.Component.TilesBlockID, len(res.Listings))
	}
	log.Printf("[home-hydrate] done hydrated=%d skipped=%d", hydrated, skipped)
	return out, nil
}

func clearPropertyTiles(body string, components []TilesComponent) (string, []TilesComponent) {
	propertyComponents := propertyTileComponents(components)
	out := body
	for _, comp := range propertyComponents {
		replaced, ok := clearTileRows(out, comp.TilesBlockID)
		if !ok {
			log.Printf("[home-hydrate] placeholder missed id=%q (block markup not found)", comp.TilesBlockID)
			continue
		}
		out = replaced
	}
	return out, propertyComponents
}

func propertyTileComponents(components []TilesComponent) []TilesComponent {
	propertyComponents := make([]TilesComponent, 0, len(components))
	for _, comp := range components {
		if !strings.EqualFold(strings.TrimSpace(comp.TilesComponentType), "property") {
			continue
		}
		blockID := strings.TrimSpace(comp.TilesBlockID)
		if blockID == "" {
			continue
		}
		comp.TilesBlockID = blockID
		propertyComponents = append(propertyComponents, comp)
	}
	return propertyComponents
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

type tileTemplateData struct {
	Component TilesComponent
	Listings  []tileTemplateListing
}

const tileStayNights = 7

type tileTemplateListing struct {
	Index            int
	ID               string
	DOMID            string
	Title            string
	DisplayTitle     string
	Image            string
	DetailURL        string
	OpenExternal     bool
	NightlyPrice     string
	SevenNightPrice  string
	StayNights       int
	Type             string
	URL              string
	Stars            []int
	HasReviewScore   bool
	ReviewScore      string
	ReviewCount      int
	ReviewCountLabel string
	ReviewLikeState  string
	Attributes       []string
	PartnerKey       string
	PartnerName      string
	Amenities        []tileTemplateAmenity
	Breadcrumb       []string
	SlideIndicators  []tileSlideIndicator
}

type tileTemplateAmenity struct {
	Name        string
	DisplayName string
	IconURL     string
}

type tileSlideIndicator struct {
	Index int
	Class string
}

func loadTilesTemplate() (*template.Template, error) {
	root, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "templates", "partials", "property_tiles.tpl")
	tilesTemplate, err := template.ParseFiles(path)
	if err != nil {
		return nil, fmt.Errorf("parse property tiles template %q: %w", path, err)
	}
	return tilesTemplate, nil
}

// RenderCards renders listing cards using the shared local property-tiles template.
func RenderCards(component TilesComponent, listings []travel.Listing) (string, error) {
	tilesTemplate, err := loadTilesTemplate()
	if err != nil {
		return "", err
	}
	return renderCards(tilesTemplate, component, listings)
}

func renderCards(tilesTemplate *template.Template, component TilesComponent, listings []travel.Listing) (string, error) {
	data := tileTemplateData{
		Component: component,
	}
	for i, item := range listings {
		indicators := make([]tileSlideIndicator, 5)
		for slide := range indicators {
			class := "point"
			if slide == 0 {
				class += " current"
			}
			indicators[slide] = tileSlideIndicator{Index: slide, Class: class}
		}
		stars := make([]int, item.DisplayStars())
		for star := range stars {
			stars[star] = star
		}
		score, hasScore := item.DisplayReviewScore()
		reviewCount := item.DisplayReviewCount()
		partner := item.DisplayPartner()
		likeState := "has-review"
		if !hasScore && reviewCount == 0 {
			likeState = "no-review"
		}
		reviewScore := ""
		if hasScore {
			reviewScore = strconv.FormatFloat(score, 'f', 1, 64)
		}
		id := item.DisplayID()
		counts := item.Property.Counts
		nightlyPrice, sevenNightPrice := item.DisplayPriceBreakdown(tileStayNights)
		detailURL := item.DisplayURL()
		if component.LinkToDetails {
			detailURL = "/property/" + url.PathEscape(id)
			if keyword := strings.TrimSpace(component.Keyword); keyword != "" {
				detailURL += "?destination=" + url.QueryEscape(keyword)
			}
		}
		data.Listings = append(data.Listings, tileTemplateListing{
			Index:        i,
			ID:           id,
			DOMID:        "dyn-" + id + "-" + strconv.Itoa(i),
			Title:        item.DisplayTitle(),
			DisplayTitle: truncateTileText(item.DisplayTitle(), 55),
			// Image:         item.DisplayImage(),
			Image:            "/images/" + strconv.Itoa(i%4+1) + ".jpg",
			DetailURL:        detailURL,
			OpenExternal:     !component.LinkToDetails,
			NightlyPrice:     nightlyPrice,
			SevenNightPrice:  sevenNightPrice,
			StayNights:       tileStayNights,
			Type:             item.DisplayType(),
			URL:              item.DisplayURL(),
			Stars:            stars,
			HasReviewScore:   hasScore,
			ReviewScore:      reviewScore,
			ReviewCount:      reviewCount,
			ReviewCountLabel: reviewCountLabel(reviewCount),
			ReviewLikeState:  likeState,
			Attributes:       listingAttributes(counts),
			PartnerKey:       partner.Key,
			PartnerName:      partner.Name,
			Amenities:        templateAmenities(item.DisplayAmenities()),
			Breadcrumb:       item.DisplayBreadcrumb(),
			SlideIndicators:  indicators,
		})
	}

	var b strings.Builder
	if err := tilesTemplate.ExecuteTemplate(&b, "property_tiles.tpl", data); err != nil {
		return "", err
	}
	return b.String(), nil
}

func listingAttributes(counts travel.ListingCounts) []string {
	var attributes []string
	if counts.Bedroom > 0 {
		attributes = append(attributes, countLabel(counts.Bedroom, "Bedroom", "Bedrooms"))
	}
	if counts.Bathroom > 0 {
		attributes = append(attributes, countLabel(counts.Bathroom, "Bath", "Baths"))
	}
	if counts.Occupancy > 0 {
		attributes = append(attributes, countLabel(counts.Occupancy, "Guest", "Guests"))
	}
	return attributes
}

func countLabel(count int, singular, plural string) string {
	label := plural
	if count == 1 {
		label = singular
	}
	return strconv.Itoa(count) + " " + label
}

func templateAmenities(labels []string) []tileTemplateAmenity {
	amenities := make([]tileTemplateAmenity, 0, len(labels))
	for _, label := range labels {
		iconURL := ""
		switch strings.ToLower(strings.TrimSpace(label)) {
		case "parking":
			iconURL = "/static/img/parking.svg"
		case "pool", "private pool":
			iconURL = "/static/img/pool.svg"
		}
		amenities = append(amenities, tileTemplateAmenity{
			Name:        label,
			DisplayName: truncateTileText(label, 22),
			IconURL:     iconURL,
		})
	}
	return amenities
}

func truncateTileText(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return strings.TrimRight(string(runes[:maxRunes-3]), " ") + "..."
}

func reviewCountLabel(n int) string {
	if n == 1 {
		return "(1 Review)"
	}
	return "(" + strconv.Itoa(n) + " Reviews)"
}

// RepoRoot finds the working directory that contains the home property template.
func RepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "templates", "partials", "property_tiles.tpl")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("find repository root containing templates/partials/property_tiles.tpl from %q", wd)
}
