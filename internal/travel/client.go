package travel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultImageServiceBase = "https://imgservice.varoom.com"

// Client talks to the TravelAPI location + category endpoints.
type Client struct {
	httpClient *http.Client
	baseURL    string
	origin     string
	apiKey     string
	imageBase  string
}

// NewClient builds a TravelAPI client.
func NewClient(baseURL, origin, apiKey string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 20 * time.Second},
		baseURL:    strings.TrimRight(baseURL, "/"),
		origin:     origin,
		apiKey:     apiKey,
		imageBase:  defaultImageServiceBase,
	}
}

// PropertyImageURL builds an imgservice URL for a FeatureImage value.
// .jpg filenames use /640x417/; other values (opaque image tokens) use /jpg/.
func PropertyImageURL(imageBaseURL, featureImage string) string {
	featureImage = strings.TrimSpace(featureImage)
	imageBaseURL = strings.TrimRight(imageBaseURL, "/")

	if featureImage == "" {
		return ""
	}

	if strings.HasSuffix(strings.ToLower(featureImage), ".jpg") {
		return imageBaseURL + "/640x417/" + featureImage
	}

	return imageBaseURL + "/jpg/" + featureImage
}

// LocationResponse matches TravelAPI /location JSON.
type LocationResponse struct {
	Keyword string          `json:"Keyword"`
	GeoInfo LocationGeoInfo `json:"GeoInfo"`
	Slug    string          `json:"Slug"`
}

// LocationGeoInfo holds geo fields from /location.
type LocationGeoInfo struct {
	LocationSlug     string `json:"LocationSlug"`
	Slug             string `json:"Slug"`
	Country          string `json:"Country"`
	State            string `json:"State"`
	FormattedAddress string `json:"FormattedAddress"`
}

// CategoryResponse matches TravelAPI /category/details JSON.
type CategoryResponse struct {
	GeoInfo                     json.RawMessage `json:"GeoInfo"`
	Result                      CategoryResult  `json:"Result"`
	Sts                         json.RawMessage `json:"Sts"`
	Success                     bool            `json:"Success"`
	ShowFallbackData            bool            `json:"ShowFallbackData"`
	IsRealTimeAvailabilityFound bool            `json:"IsRealTimeAvailabilityFound"`
}

// CategoryResult holds listing results; TravelAPI returns nested Items.
type CategoryResult struct {
	Count      int       `json:"Count"`
	Items      []Listing `json:"Items"`
	Properties []Listing `json:"Properties"`
	List       []Listing `json:"List"`
	Activities []Listing `json:"Activities"`
}

// Listing matches a Result.Items entry (Property / Partner / GeoInfo nested).
// Flat fields remain for older/fixture payloads.
type Listing struct {
	ID       string          `json:"ID"`
	Id       string          `json:"Id"`
	GeoInfo  ListingGeoInfo  `json:"GeoInfo"`
	Property ListingProperty `json:"Property"`
	Partner  ListingPartner  `json:"Partner"`

	// Flat fallbacks
	PropertyID    string      `json:"PropertyID"`
	Title         string      `json:"Title"`
	Name          string      `json:"Name"`
	PropertyName  string      `json:"PropertyName"`
	Image         string      `json:"Image"`
	ImageURL      string      `json:"ImageURL"`
	Thumbnail     string      `json:"Thumbnail"`
	FeaturedImage string      `json:"FeaturedImage"`
	Price         interface{} `json:"Price"`
	PriceFrom     interface{} `json:"PriceFrom"`
	FromPrice     interface{} `json:"FromPrice"`
	Currency      string      `json:"Currency"`
	PropertyType  string      `json:"PropertyType"`
	Type          string      `json:"Type"`
	ReviewScore   interface{} `json:"ReviewScore"`
	Rating        interface{} `json:"Rating"`
	ReviewCount   interface{} `json:"ReviewCount"`
	URL           string      `json:"URL"`
	Link          string      `json:"Link"`
	Slug          string      `json:"Slug"`
	Location      string      `json:"Location"`
	Address       string      `json:"Address"`
	Amenities     []string    `json:"Amenities"`
}

// ListingGeoInfo is per-item geo from category details.
type ListingGeoInfo struct {
	City    string `json:"City"`
	Country string `json:"Country"`
	Display string `json:"Display"`
	Lat     string `json:"Lat"`
	Lng     string `json:"Lng"`
}

// ListingProperty is the nested Property object on category items.
type ListingProperty struct {
	PropertyName   string      `json:"PropertyName"`
	PropertySlug   string      `json:"PropertySlug"`
	PropertyType   string      `json:"PropertyType"`
	FeatureImage   string      `json:"FeatureImage"`
	Price          interface{} `json:"Price"`
	CachePrice     interface{} `json:"CachePrice"`
	ReviewScore    interface{} `json:"ReviewScore"`
	TopAmenities   []string    `json:"TopAmenities"`
	Counts         ListingCounts `json:"Counts"`
}

// ListingCounts holds bedroom/bathroom/review counts.
type ListingCounts struct {
	Bedroom   int `json:"Bedroom"`
	Bathroom  int `json:"Bathroom"`
	Reviews   int `json:"Reviews"`
	Occupancy int `json:"Occupancy"`
}

// ListingPartner holds partner booking links.
type ListingPartner struct {
	ID       string `json:"ID"`
	URL      string `json:"URL"`
	CacheURL string `json:"CacheURL"`
}

// Listings returns the first non-empty listing slice on the result.
func (r CategoryResult) Listings() []Listing {
	switch {
	case len(r.Items) > 0:
		return r.Items
	case len(r.Properties) > 0:
		return r.Properties
	case len(r.List) > 0:
		return r.List
	case len(r.Activities) > 0:
		return r.Activities
	default:
		return nil
	}
}

// DisplayTitle picks the best available title field.
func (l Listing) DisplayTitle() string {
	for _, v := range []string{l.Property.PropertyName, l.Title, l.Name, l.PropertyName} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "Property"
}

// DisplayImage picks the best available image URL.
// Relative FeatureImage values are resolved via PropertyImageURL.
func (l Listing) DisplayImage() string {
	return l.DisplayImageWithBase(defaultImageServiceBase)
}

// DisplayImageWithBase resolves listing images using the given imgservice base URL.
func (l Listing) DisplayImageWithBase(imageBaseURL string) string {
	for _, v := range []string{
		l.Image,
		l.ImageURL,
		l.Thumbnail,
		l.FeaturedImage,
		l.Property.FeatureImage,
	} {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			return v
		}
		return PropertyImageURL(imageBaseURL, v)
	}
	return ""
}

// DisplayID picks a stable id for DOM attributes.
func (l Listing) DisplayID() string {
	for _, v := range []string{l.ID, l.Id, l.PropertyID, l.Property.PropertySlug, l.Slug} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "item"
}

// DisplayPrice formats a from-price label when possible.
func (l Listing) DisplayPrice() string {
	for _, v := range []interface{}{
		l.PriceFrom,
		l.FromPrice,
		l.Price,
		l.Property.Price,
		l.Property.CachePrice,
	} {
		if v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) != "" {
				if strings.Contains(strings.ToLower(t), "from") {
					return t
				}
				return "From " + t
			}
		case float64:
			cur := l.Currency
			if cur == "" || cur == "USD" {
				cur = "$"
			}
			return fmt.Sprintf("From %s%.0f", cur, t)
		case json.Number:
			f, err := t.Float64()
			if err == nil {
				return fmt.Sprintf("From $%.0f", f)
			}
		case int:
			cur := l.Currency
			if cur == "" || cur == "USD" {
				cur = "$"
			}
			return fmt.Sprintf("From %s%d", cur, t)
		}
	}
	return ""
}

// DisplayType returns property type text.
func (l Listing) DisplayType() string {
	for _, v := range []string{l.Property.PropertyType, l.PropertyType, l.Type} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// DisplayLocation returns a human location string.
func (l Listing) DisplayLocation() string {
	for _, v := range []string{l.GeoInfo.Display, l.GeoInfo.City, l.Location, l.Address} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// DisplayURL returns the partner booking URL when present.
func (l Listing) DisplayURL() string {
	for _, v := range []string{l.Partner.URL, l.Partner.CacheURL, l.URL, l.Link} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "#"
}

// DisplayAmenities returns top amenity labels.
func (l Listing) DisplayAmenities() []string {
	if len(l.Property.TopAmenities) > 0 {
		return l.Property.TopAmenities
	}
	return l.Amenities
}

// ColonizeSlug replaces '/' with ':' for category detail paths.
func ColonizeSlug(slug string) string {
	return strings.ReplaceAll(strings.Trim(slug, "/"), "/", ":")
}

// ResolveLocation looks up a location slug for a keyword.
func (c *Client) ResolveLocation(ctx context.Context, keyword string) (*LocationResponse, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("keyword is required")
	}
	u := fmt.Sprintf("%s/location?keyword=%s", c.baseURL, url.QueryEscape(keyword))
	var out LocationResponse
	if err := c.getJSON(ctx, "location", u, &out); err != nil {
		log.Printf("[travelapi] location failed keyword=%q err=%v", keyword, err)
		return nil, err
	}
	slug := strings.TrimSpace(out.Slug)
	if slug == "" {
		slug = strings.TrimSpace(out.GeoInfo.Slug)
	}
	if slug == "" {
		slug = strings.TrimSpace(out.GeoInfo.LocationSlug)
	}
	if slug == "" {
		err := fmt.Errorf("location slug missing for keyword %q", keyword)
		log.Printf("[travelapi] location failed keyword=%q err=%v", keyword, err)
		return nil, err
	}
	out.Slug = slug
	log.Printf("[travelapi] location ok keyword=%q slug=%q", keyword, slug)
	return &out, nil
}

// CategoryDetails fetches category details for a location slug.
// Upstream `items` is a boolean include-flag (true/false or 1/0), not a page size.
// Omitting it returns GeoInfo-only payloads with Result.Count=0; numeric values like
// items=12 fail with "items must be a valid boolean."
func (c *Client) CategoryDetails(ctx context.Context, locationSlug string) (*CategoryResponse, error) {
	locationSlug = strings.TrimSpace(locationSlug)
	if locationSlug == "" {
		return nil, fmt.Errorf("location slug is required")
	}
	colonSlug := ColonizeSlug(locationSlug)
	// Keep ':' unescaped in the path (TravelAPI expects usa:arizona, not %3A).
	u := fmt.Sprintf("%s/category/details/%s?items=true", c.baseURL, colonSlug)
	var out CategoryResponse
	if err := c.getJSON(ctx, "category", u, &out); err != nil {
		log.Printf("[travelapi] category failed slug=%q err=%v", colonSlug, err)
		return nil, err
	}
	listings := len(out.Result.Listings())
	log.Printf("[travelapi] category ok slug=%q result_count=%d listings=%d",
		colonSlug, out.Result.Count, listings)
	return &out, nil
}

// GetActivities resolves location then fetches category details.
func (c *Client) GetActivities(ctx context.Context, location string) (*CategoryResponse, error) {
	log.Printf("[travelapi] get-activities start location=%q", location)
	loc, err := c.ResolveLocation(ctx, location)
	if err != nil {
		log.Printf("[travelapi] get-activities failed location=%q stage=location err=%v", location, err)
		return nil, err
	}
	cat, err := c.CategoryDetails(ctx, loc.Slug)
	if err != nil {
		log.Printf("[travelapi] get-activities failed location=%q slug=%q stage=category err=%v", location, loc.Slug, err)
		return nil, err
	}
	log.Printf("[travelapi] get-activities ok location=%q slug=%q listings=%d",
		location, loc.Slug, len(cat.Result.Listings()))
	return cat, nil
}

func (c *Client) getJSON(ctx context.Context, op, rawURL string, dest any) error {
	start := time.Now()
	log.Printf("[travelapi] request start op=%s origin=%q url=%s", op, c.origin, rawURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		log.Printf("[travelapi] request error op=%s stage=build elapsed=%s err=%v", op, time.Since(start).Round(time.Millisecond), err)
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// TravelAPI expects Origin + X-Api-Key on both /location and /category/details.
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	if c.apiKey != "" {
		req.Header.Set("X-Api-Key", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Printf("[travelapi] request error op=%s stage=http elapsed=%s err=%v", op, time.Since(start).Round(time.Millisecond), err)
		return fmt.Errorf("GET %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[travelapi] request error op=%s stage=read status=%d elapsed=%s err=%v",
			op, resp.StatusCode, time.Since(start).Round(time.Millisecond), err)
		return fmt.Errorf("read %s: %w", rawURL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 180 {
			snippet = snippet[:180] + "…"
		}
		log.Printf("[travelapi] request error op=%s stage=status status=%d bytes=%d elapsed=%s body=%q",
			op, resp.StatusCode, len(body), time.Since(start).Round(time.Millisecond), snippet)
		if snippet != "" {
			return fmt.Errorf("upstream status %d for %s: %s", resp.StatusCode, rawURL, snippet)
		}
		return fmt.Errorf("upstream status %d for %s", resp.StatusCode, rawURL)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		log.Printf("[travelapi] request error op=%s stage=decode status=%d bytes=%d elapsed=%s err=%v",
			op, resp.StatusCode, len(body), time.Since(start).Round(time.Millisecond), err)
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	log.Printf("[travelapi] request ok op=%s status=%d bytes=%d elapsed=%s",
		op, resp.StatusCode, len(body), time.Since(start).Round(time.Millisecond))
	return nil
}
