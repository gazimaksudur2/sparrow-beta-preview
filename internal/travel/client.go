package travel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultImageServiceBase = "https://imgservice.varoom.com"

// Client talks to the TravelAPI location + category endpoints.
type Client struct {
	httpClient      *http.Client
	baseURL         string
	categoryBaseURL string
	origin          string
	apiKey          string
	imageBase       string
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

// SetCategoryBaseURL switches category-details calls while leaving location resolution on baseURL.
func (c *Client) SetCategoryBaseURL(categoryBaseURL string) {
	categoryBaseURL = strings.TrimRight(strings.TrimSpace(categoryBaseURL), "/")
	if categoryBaseURL == "" {
		c.categoryBaseURL = ""
		return
	}
	c.categoryBaseURL = categoryBaseURL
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
	LocationID       string `json:"LocationID"`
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
	Count         int       `json:"Count"`
	AverageRating float64   `json:"AverageRating,omitempty"`
	UpdatedAt     string    `json:"UpdatedAt,omitempty"`
	NextCursor    string    `json:"NextCursor,omitempty"`
	Items         []Listing `json:"Items"`
	Properties    []Listing `json:"Properties"`
	List          []Listing `json:"List"`
	Activities    []Listing `json:"Activities"`
}

// Listing matches a Result.Items entry (Property / Partner / GeoInfo nested).
// Flat fields remain for older/fixture payloads.
type Listing struct {
	ID              string          `json:"ID"`
	Id              string          `json:"Id"`
	PropertyGroupID string          `json:"PropertyGroupID"`
	Feed            int             `json:"Feed"`
	GeoInfo         ListingGeoInfo  `json:"GeoInfo"`
	Property        ListingProperty `json:"Property"`
	Partner         ListingPartner  `json:"Partner"`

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
	LocationID  string        `json:"LocationID"`
	City        string        `json:"City"`
	Country     string        `json:"Country"`
	CountryCode string        `json:"CountryCode"`
	Display     string        `json:"Display"`
	Lat         string        `json:"Lat"`
	Lng         string        `json:"Lng"`
	Categories  []GeoCategory `json:"Categories"`
}

// GeoCategory is one breadcrumb level (country, state, region, city, neighborhood...)
// on a listing's GeoInfo.
type GeoCategory struct {
	LocationID string   `json:"LocationID"`
	Name       string   `json:"Name"`
	Slug       string   `json:"Slug"`
	Type       string   `json:"Type"`
	Display    []string `json:"Display"`
}

// ListingProperty is the nested Property object on category items.
type ListingProperty struct {
	PropertyName       string                `json:"PropertyName"`
	PropertySlug       string                `json:"PropertySlug"`
	PropertyTypeID     int                   `json:"PropertyTypeID"`
	PropertyType       string                `json:"PropertyType"`
	LicenseNumber      string                `json:"LicenseNumber"`
	IsNew              bool                  `json:"IsNew"`
	Subtitle           string                `json:"Subtitle"`
	ShortDescription   string                `json:"ShortDescription"`
	Description        string                `json:"Description"`
	RoomType           string                `json:"RoomType"`
	FeatureImage       string                `json:"FeatureImage"`
	Price              interface{}           `json:"Price"`
	CachePrice         interface{}           `json:"CachePrice"`
	ReviewScore        interface{}           `json:"ReviewScore"`
	StarRating         interface{}           `json:"StarRating"`
	RoomSize           float64               `json:"RoomSize"`
	Beds               []ListingBed          `json:"Beds"`
	AmenityGroups      []ListingAmenityGroup `json:"AmenityGroups"`
	Facilities         []ListingFacility     `json:"Facilities"`
	Policies           []ListingPolicy       `json:"Policies"`
	TopAmenities       []string              `json:"TopAmenities"`
	TopListedAmenities []ListingAmenity      `json:"TopListedAmenities"`
	Amenities          map[string]string     `json:"Amenities"`
	EcoFriendly        *bool                 `json:"EcoFriendly"`
	IsEcoFriendly      *bool                 `json:"IsEcoFriendly"`
	PetFriendly        *bool                 `json:"PetFriendly"`
	IsPetFriendly      *bool                 `json:"IsPetFriendly"`
	UpdatedAt          string                `json:"UpdatedAt"`
	Counts             ListingCounts         `json:"Counts"`
}

// ListingAmenity is one named amenity in TopListedAmenities.
type ListingAmenity struct {
	ID   string `json:"ID"`
	Name string `json:"Name"`
}

// ListingBed is a bed type and quantity provided by the listing API.
type ListingBed struct {
	BedType  string `json:"BedType"`
	Quantity int    `json:"Quantity"`
}

// ListingAmenityGroup groups linked amenities by their API category.
type ListingAmenityGroup struct {
	Category string           `json:"Category"`
	Items    []ListingAmenity `json:"Items"`
}

// ListingFacility groups detailed facility descriptions by category.
type ListingFacility struct {
	Category string   `json:"Category"`
	Items    []string `json:"Items"`
}

// ListingPolicy is a partner-provided property policy.
type ListingPolicy struct {
	PolicyType string `json:"PolicyType"`
	Title      string `json:"Title"`
	Details    string `json:"Details"`
	Allowed    *bool  `json:"Allowed"`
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
	Name     string `json:"Name"`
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

// DisplayPrice formats a from-price label when possible (e.g. "From $1,234").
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
			return "From " + l.currencySymbol() + groupThousands(int64(math.Round(t)))
		case json.Number:
			f, err := t.Float64()
			if err == nil {
				return "From $" + groupThousands(int64(math.Round(f)))
			}
		case int:
			return "From " + l.currencySymbol() + groupThousands(int64(t))
		}
	}
	return ""
}

// PriceAmount returns the first valid numeric nightly price exposed by the API.
func (l Listing) PriceAmount() (float64, bool) {
	for _, value := range []interface{}{l.PriceFrom, l.FromPrice, l.Price, l.Property.Price, l.Property.CachePrice} {
		amount, ok := toFloat(value)
		if ok && amount >= 0 && !math.IsNaN(amount) && !math.IsInf(amount, 0) {
			return amount, true
		}
	}
	return 0, false
}

// DisplayPriceBreakdown formats the nightly price and a multi-night total.
func (l Listing) DisplayPriceBreakdown(nights int) (string, string) {
	if nights < 1 {
		return "", ""
	}

	if amount, ok := l.PriceAmount(); ok {
		format := func(value float64) string {
			return l.currencySymbol() + groupThousands(int64(math.Round(value)))
		}
		return format(amount), format(amount * float64(nights))
	}

	price := strings.TrimSpace(l.DisplayPrice())
	if strings.HasPrefix(strings.ToLower(price), "from ") {
		price = strings.TrimSpace(price[len("from "):])
	}
	return price, ""
}

func (l Listing) currencySymbol() string {
	if l.Currency == "" || l.Currency == "USD" {
		return "$"
	}
	return l.Currency
}

// groupThousands renders n with comma separators (1234567 -> "1,234,567").
func groupThousands(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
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
	if len(l.Property.TopListedAmenities) > 0 {
		amenities := make([]string, 0, len(l.Property.TopListedAmenities))
		for _, amenity := range l.Property.TopListedAmenities {
			if name := strings.TrimSpace(amenity.Name); name != "" {
				amenities = append(amenities, name)
			}
		}
		return amenities
	}
	if len(l.Property.Amenities) > 0 {
		amenities := make([]string, 0, len(l.Property.Amenities))
		for _, name := range l.Property.Amenities {
			if name = strings.TrimSpace(name); name != "" {
				amenities = append(amenities, name)
			}
		}
		sort.Strings(amenities)
		return amenities
	}
	return l.Amenities
}

// DisplayStars returns the property star rating rounded to 0-5 (0 = unrated).
func (l Listing) DisplayStars() int {
	f, ok := toFloat(l.Property.StarRating)
	if !ok || f <= 0 {
		return 0
	}
	n := int(math.Round(f))
	if n > 5 {
		n = 5
	}
	return n
}

// DisplayReviewScore returns the guest review score and whether one exists.
func (l Listing) DisplayReviewScore() (float64, bool) {
	for _, v := range []interface{}{l.Property.ReviewScore, l.ReviewScore, l.Rating} {
		if f, ok := toFloat(v); ok && f > 0 {
			return f, true
		}
	}
	return 0, false
}

// DisplayReviewCount returns the number of guest reviews (0 when unknown).
func (l Listing) DisplayReviewCount() int {
	if l.Property.Counts.Reviews > 0 {
		return l.Property.Counts.Reviews
	}
	if f, ok := toFloat(l.ReviewCount); ok && f > 0 {
		return int(f)
	}
	return 0
}

func toFloat(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

// DisplayBreadcrumb returns up to two location levels, parent first, for the
// "State > City" / "City > Neighborhood" line on a tile. Country and region
// levels are skipped; when the categories carry no city, GeoInfo.City is used
// as the parent of a neighborhood. Falls back to the single DisplayLocation
// string when there are no categories.
func (l Listing) DisplayBreadcrumb() []string {
	type crumb struct{ name, typ string }
	var crumbs []crumb
	for _, c := range l.GeoInfo.Categories {
		name := strings.TrimSpace(c.Name)
		typ := strings.ToLower(strings.TrimSpace(c.Type))
		if name == "" || typ == "country" || typ == "region" {
			continue
		}
		crumbs = append(crumbs, crumb{name, typ})
	}
	if len(crumbs) == 0 {
		if loc := l.DisplayLocation(); loc != "" {
			return []string{loc}
		}
		return nil
	}

	if city := strings.TrimSpace(l.GeoInfo.City); city != "" {
		hasCity := false
		for _, c := range crumbs {
			if c.typ == "city" || c.typ == "locality" || strings.EqualFold(c.name, city) {
				hasCity = true
				break
			}
		}
		if !hasCity {
			last := len(crumbs) - 1
			if crumbs[last].typ == "state" {
				crumbs = append(crumbs, crumb{city, "city"})
			} else {
				crumbs = append(crumbs[:last], crumb{city, "city"}, crumbs[last])
			}
		}
	}

	var names []string
	for _, c := range crumbs {
		if n := len(names); n > 0 && strings.EqualFold(names[n-1], c.name) {
			continue
		}
		names = append(names, c.name)
	}
	if len(names) > 2 {
		names = names[len(names)-2:]
	}
	return names
}

// PartnerBrand identifies the booking partner behind a listing.
// Key is "booking", "expedia", "vrbo", "other" or "" (unknown).
type PartnerBrand struct {
	Key  string
	Name string
}

// DisplayPartner prefers the API partner name and uses the URL host to identify its brand.
func (l Listing) DisplayPartner() PartnerBrand {
	partnerName := strings.TrimSpace(l.Partner.Name)
	for _, raw := range []string{l.Partner.URL, l.Partner.CacheURL, l.URL, l.Link} {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if host == "" {
			continue
		}
		brand := brandFromHost(host)
		if partnerName != "" {
			brand.Name = partnerName
		}
		return brand
	}
	if partnerName != "" {
		return PartnerBrand{Key: "other", Name: partnerName}
	}
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(l.ID)), "BC-") {
		return PartnerBrand{Key: "booking", Name: "Booking.com"}
	}
	return PartnerBrand{}
}

func brandFromHost(host string) PartnerBrand {
	labels := strings.Split(host, ".")
	has := func(label string) bool {
		for _, p := range labels {
			if p == label {
				return true
			}
		}
		return false
	}
	switch {
	case host == "booking.com" || strings.HasSuffix(host, ".booking.com"):
		return PartnerBrand{Key: "booking", Name: "Booking.com"}
	case host == "vrbo.com" || strings.HasSuffix(host, ".vrbo.com"):
		return PartnerBrand{Key: "vrbo", Name: "Vrbo"}
	case has("expedia"):
		return PartnerBrand{Key: "expedia", Name: "Expedia"}
	}
	name := labels[0]
	if n := len(labels); n >= 2 {
		name = labels[n-2]
		switch name {
		case "co", "com", "org", "net", "ac":
			if n >= 3 {
				name = labels[n-3]
			}
		}
	}
	if name == "" {
		return PartnerBrand{}
	}
	return PartnerBrand{Key: "other", Name: strings.ToUpper(name[:1]) + name[1:]}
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
	categoryBaseURL := c.categoryBaseURL
	if categoryBaseURL == "" {
		categoryBaseURL = c.baseURL
	}
	u := fmt.Sprintf("%s/category/details/%s?items=true", categoryBaseURL, colonSlug)
	// fmt.Printf("[travelapi] category request slug=%q url=%s\n", colonSlug, u)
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

// CategoryDetailsJSON returns the upstream category response without reshaping it.
func (c *Client) CategoryDetailsJSON(ctx context.Context, locationSlug string, query url.Values) ([]byte, error) {
	locationSlug = strings.TrimSpace(locationSlug)
	if locationSlug == "" {
		return nil, fmt.Errorf("location slug is required")
	}
	categoryBaseURL := c.categoryBaseURL
	if categoryBaseURL == "" {
		categoryBaseURL = c.baseURL
	}
	u, err := url.Parse(fmt.Sprintf("%s/category/details/%s",
		strings.TrimRight(categoryBaseURL, "/"), ColonizeSlug(locationSlug)))
	if err != nil {
		return nil, fmt.Errorf("build category URL: %w", err)
	}
	u.RawQuery = query.Encode()
	raw, err := c.getRaw(ctx, "category", u.String())
	if err != nil {
		return nil, err
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("decode %s: invalid JSON", u.String())
	}
	return raw, nil
}

// GetActivities resolves location then fetches category details.
func (c *Client) GetActivities(ctx context.Context, location string) (*CategoryResponse, error) {
	log.Printf("[travelapi] get-activities start location=%q", location)
	loc, err := c.ResolveLocation(ctx, location)
	if err != nil {
		log.Printf("[travelapi] get-activities failed location=%q stage=location err=%v", location, err)
		return nil, err
	}
	categorySlug := loc.Slug
	if c.categoryBaseURL != "" && loc.GeoInfo.LocationID != "" {
		categorySlug = appendLocationID(categorySlug, loc.GeoInfo.LocationID)
	}
	cat, err := c.CategoryDetails(ctx, categorySlug)
	if err != nil {
		log.Printf("[travelapi] get-activities failed location=%q slug=%q stage=category err=%v", location, loc.Slug, err)
		return nil, err
	}
	log.Printf("[travelapi] get-activities ok location=%q slug=%q listings=%d",
		location, loc.Slug, len(cat.Result.Listings()))
	return cat, nil
}

// GetListings resolves the search keyword and requests filtered category results.
func (c *Client) GetListings(ctx context.Context, location string, query url.Values) (*CategoryResponse, error) {
	loc, err := c.ResolveLocation(ctx, location)
	if err != nil {
		return nil, fmt.Errorf("resolve listing location: %w", err)
	}

	return c.GetListingsBySlug(ctx, loc.Slug, loc.GeoInfo.LocationID, query)
}

// GetListingsBySlug fetches listings for an API location slug without resolving a keyword.
func (c *Client) GetListingsBySlug(ctx context.Context, locationSlug, locationID string, query url.Values) (*CategoryResponse, error) {
	locationSlug = strings.TrimSpace(locationSlug)
	locationID = strings.TrimSpace(locationID)
	if !ValidLocationSlug(locationSlug) {
		return nil, fmt.Errorf("valid location slug is required")
	}
	if locationID != "" {
		id, err := strconv.ParseUint(locationID, 10, 64)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("location ID must be a positive integer")
		}
	}
	categorySlug := locationSlug
	if c.categoryBaseURL != "" && locationID != "" {
		categorySlug = appendLocationID(categorySlug, locationID)
	}
	return c.getListingsByCategorySlug(ctx, categorySlug, query)
}

func (c *Client) getListingsByCategorySlug(ctx context.Context, categorySlug string, query url.Values) (*CategoryResponse, error) {
	params := make(url.Values, len(query)+1)
	for key, values := range query {
		params[key] = append([]string(nil), values...)
	}
	params.Set("items", "1")

	raw, err := c.CategoryDetailsJSON(ctx, categorySlug, params)
	if err != nil {
		return nil, fmt.Errorf("fetch filtered category listings: %w", err)
	}
	var response CategoryResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("decode filtered category listings: %w", err)
	}
	return &response, nil
}

// ValidLocationSlug reports whether a slash-delimited API location slug is safe to use.
func ValidLocationSlug(slug string) bool {
	if slug == "" || len(slug) > 500 || strings.Trim(slug, "/") != slug {
		return false
	}
	for _, part := range strings.Split(slug, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
				return false
			}
		}
	}
	return true
}

// ListingDetails returns a single listing by the ID from a category response.
func (c *Client) ListingDetails(ctx context.Context, listingID string) (*Listing, error) {
	listingID = strings.TrimSpace(listingID)
	if listingID == "" {
		return nil, fmt.Errorf("listing ID is required")
	}
	categoryBaseURL := c.categoryBaseURL
	if categoryBaseURL == "" {
		categoryBaseURL = c.baseURL
	}
	rawURL := fmt.Sprintf("%s/listing/details/%s", strings.TrimRight(categoryBaseURL, "/"), url.PathEscape(listingID))
	var listing Listing
	if err := c.getJSON(ctx, "listing details", rawURL, &listing); err != nil {
		return nil, err
	}
	return &listing, nil
}

func appendLocationID(slug, locationID string) string {
	slug = strings.TrimRight(strings.TrimSpace(slug), "/:")
	if slug != "" && slug[strings.LastIndexAny(slug, "/:")+1:] == locationID {
		return slug
	}
	if slug == "" {
		return locationID
	}
	return slug + "/" + locationID
}

func (c *Client) getJSON(ctx context.Context, op, rawURL string, dest any) error {
	body, err := c.getRaw(ctx, op, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dest); err != nil {
		log.Printf("[travelapi] request error op=%s stage=decode bytes=%d err=%v",
			op, len(body), err)
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

func (c *Client) getRaw(ctx context.Context, op, rawURL string) ([]byte, error) {
	start := time.Now()
	log.Printf("[travelapi] request start op=%s origin=%q url=%s", op, c.origin, rawURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		log.Printf("[travelapi] request error op=%s stage=build elapsed=%s err=%v", op, time.Since(start).Round(time.Millisecond), err)
		return nil, fmt.Errorf("build request: %w", err)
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
		return nil, fmt.Errorf("GET %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[travelapi] request error op=%s stage=read status=%d elapsed=%s err=%v",
			op, resp.StatusCode, time.Since(start).Round(time.Millisecond), err)
		return nil, fmt.Errorf("read %s: %w", rawURL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 180 {
			snippet = snippet[:180] + "…"
		}
		log.Printf("[travelapi] request error op=%s stage=status status=%d bytes=%d elapsed=%s body=%q",
			op, resp.StatusCode, len(body), time.Since(start).Round(time.Millisecond), snippet)
		if snippet != "" {
			return nil, fmt.Errorf("upstream status %d for %s: %s", resp.StatusCode, rawURL, snippet)
		}
		return nil, fmt.Errorf("upstream status %d for %s", resp.StatusCode, rawURL)
	}
	log.Printf("[travelapi] request ok op=%s status=%d bytes=%d elapsed=%s",
		op, resp.StatusCode, len(body), time.Since(start).Round(time.Millisecond))
	return body, nil
}
