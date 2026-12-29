package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/cdn"
	"sparrowPresto/internal/home"
	pageRender "sparrowPresto/internal/render"
	"sparrowPresto/internal/travel"
	"sparrowPresto/services"
)

const (
	propertyPageTimeout  = 20 * time.Second
	propertyPageSize     = 9
	propertyShellTimeout = 5 * time.Second
)

type PropertyListingController struct{ web.Controller }

type PropertyDetailsController struct{ web.Controller }

type listingFilters struct {
	destination   string
	dateStart     string
	dateEnd       string
	guests        string
	minPrice      string
	maxPrice      string
	petFriendly   string
	ecoFriendly   string
	locationSlug  string
	locationID    string
	amenities     []string
	propertyTypes []string
	cursor        string
}

type pageFilterOption struct {
	ID       string
	Name     string
	Selected bool
}

type propertyListingPageData struct {
	PageTitle         string
	Destination       string
	DateStart         string
	DateEnd           string
	DateRange         string
	Guests            string
	MinPrice          string
	MaxPrice          string
	PetFriendly       string
	EcoFriendly       string
	LocationSlug      string
	LocationID        string
	Amenities         []pageFilterOption
	PropertyTypes     []pageFilterOption
	Count             int
	AverageRating     float64
	UpdatedAt         string
	InitialLoadURL    string
	ClearFiltersURL   string
	HasDateRange      bool
	HasPriceFilter    bool
	ActiveFilterCount int
	PromptLocation    bool
}

type propertyDetailsPageData struct {
	ID                string
	Title             string
	HeadingTitle      string
	PageTitle         string
	Subtitle          string
	Breadcrumb        []propertyBreadcrumbItem
	Images            []string
	Stars             []int
	IsNew             bool
	HasReviewScore    bool
	ReviewScore       string
	ReviewCount       int
	ReviewCountText   string
	Attributes        []string
	Amenities         []string
	PropertyFeatures  []string
	AmenityGroups     []travel.ListingAmenityGroup
	Description       []string
	ShortDescription  string
	LicenseNumber     string
	RoomType          string
	RoomSize          string
	UpdatedAt         string
	Beds              []travel.ListingBed
	Facilities        []travel.ListingFacility
	Policies          []propertyPolicyData
	HasRoomInfo       bool
	NightlyPrice      string
	SevenNightPrice   string
	AvailabilityTitle string
	PartnerName       string
	PartnerURL        string
	NearbyLocation    string
	NearbyURL         string
	BackURL           string
}

type propertyBreadcrumbItem struct {
	Name string
	URL  string
}

type propertyPolicyData struct {
	Title       string
	Details     string
	AllowedText string
}

var listingAmenityOptions = []pageFilterOption{
	{ID: "1", Name: "Air Conditioner"},
	{ID: "2", Name: "Balcony / Terrace"},
	{ID: "5", Name: "Child Friendly"},
	{ID: "7", Name: "Internet"},
	{ID: "9", Name: "Laundry"},
	{ID: "10", Name: "Parking"},
	{ID: "11", Name: "Pet Friendly"},
	{ID: "14", Name: "TV"},
	{ID: "15", Name: "View"},
	{ID: "16", Name: "Wheelchair Accessible"},
	{ID: "27", Name: "EV Charge Station"},
	{ID: "33", Name: "Fireplace"},
	{ID: "34", Name: "Restaurant"},
	{ID: "35", Name: "Bar"},
	{ID: "59", Name: "Heating"},
}

var listingPropertyTypeOptions = []pageFilterOption{
	{ID: "1", Name: "Hotel"},
	{ID: "2", Name: "Aparthotel"},
	{ID: "3", Name: "Guesthouse"},
	{ID: "4", Name: "Inn"},
	{ID: "5", Name: "Resort"},
	{ID: "6", Name: "Villa"},
	{ID: "7", Name: "Condo"},
	{ID: "8", Name: "Ski"},
	{ID: "9", Name: "Cabins"},
	{ID: "10", Name: "Beach Houses"},
}

// Get serves the local property listing page and forwards supported filters to TravelAPI.
func (c *PropertyListingController) Get() {
	filters, err := parseListingFilters(c.Ctx.Request.URL.Query())
	if err != nil {
		writePageError(&c.Controller, http.StatusBadRequest, err.Error())
		return
	}
	if c.GetString("load_more") == "1" {
		c.loadMore(filters)
		return
	}
	if c.GetString("initial") == "1" {
		c.loadInitial(filters)
		return
	}
	if target := listingCanonicalRedirect(c.Ctx.Request.URL.Path, c.Ctx.Request.URL.RawQuery, c.Ctx.Request.URL.Query(), filters); target != "" {
		c.Redirect(target, http.StatusMovedPermanently)
		return
	}

	data := buildListingPageData(filters)
	if filters.destination == "" {
		data.PromptLocation = true
	} else {
		data.InitialLoadURL = initialListingURL(filters)
	}
	if err := renderLocalPropertyPage(&c.Controller, "templates/property/listings.html", data, http.StatusOK); err != nil {
		log.Printf("[property-listings] render error: %v", err)
		writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property listings.")
	}
}

func (c *PropertyListingController) loadInitial(filters listingFilters) {
	if filters.destination == "" {
		c.loadMoreError(http.StatusBadRequest, "A destination is required to load listings.")
		return
	}
	app := services.Get()
	if app == nil || app.Travel == nil {
		c.loadMoreError(http.StatusServiceUnavailable, "Property search is unavailable.")
		return
	}

	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), propertyPageTimeout)
	defer cancel()

	category, err := getPropertyListings(ctx, app.Travel, filters)
	if err != nil {
		log.Printf("[property-listings] initial load destination=%q: %v", filters.destination, err)
		c.loadMoreError(http.StatusBadGateway, "Could not load property listings.")
		return
	}
	listings := category.Result.Listings()
	if len(listings) > propertyPageSize {
		listings = listings[:propertyPageSize]
	}
	cards, err := home.RenderCards(home.TilesComponent{
		Keyword:            filters.destination,
		TilesBlockID:       "property-listings",
		TilesComponentType: "property",
		LinkToDetails:      true,
	}, listings)
	if err != nil {
		log.Printf("[property-listings] render initial cards destination=%q: %v", filters.destination, err)
		c.loadMoreError(http.StatusInternalServerError, "Could not render property listings.")
		return
	}

	nextPageURL, loadMoreURL := "", ""
	if next := strings.TrimSpace(category.Result.NextCursor); next != "" {
		nextPageURL = listingPageURL(filters, next, false)
		loadMoreURL = listingPageURL(filters, next, true)
	}
	c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusOK)
	c.Data["json"] = map[string]any{
		"cards":         cards,
		"count":         category.Result.Count,
		"averageRating": category.Result.AverageRating,
		"nextPageURL":   nextPageURL,
		"loadMoreURL":   loadMoreURL,
	}
	_ = c.ServeJSON()
}

func (c *PropertyListingController) loadMore(filters listingFilters) {
	if filters.destination == "" || filters.cursor == "" {
		c.loadMoreError(http.StatusBadRequest, "A destination and cursor are required to load more listings.")
		return
	}
	app := services.Get()
	if app == nil || app.Travel == nil {
		c.loadMoreError(http.StatusServiceUnavailable, "Property search is unavailable.")
		return
	}

	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), propertyPageTimeout)
	defer cancel()

	category, err := getPropertyListings(ctx, app.Travel, filters)
	if err != nil {
		log.Printf("[property-listings] load more destination=%q cursor=%q: %v", filters.destination, filters.cursor, err)
		c.loadMoreError(http.StatusBadGateway, "Could not load more listings.")
		return
	}
	listings := category.Result.Listings()
	if len(listings) > propertyPageSize {
		listings = listings[:propertyPageSize]
	}
	cards, err := home.RenderCards(home.TilesComponent{
		Keyword:            filters.destination,
		TilesBlockID:       "property-listings",
		TilesComponentType: "property",
		LinkToDetails:      true,
	}, listings)
	if err != nil {
		log.Printf("[property-listings] render more cards destination=%q: %v", filters.destination, err)
		c.loadMoreError(http.StatusInternalServerError, "Could not render more listings.")
		return
	}

	nextPageURL := ""
	if next := strings.TrimSpace(category.Result.NextCursor); next != "" {
		nextPageURL = listingPageURL(filters, next, true)
	}
	c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusOK)
	c.Data["json"] = map[string]string{
		"cards":       cards,
		"nextPageURL": nextPageURL,
	}
	_ = c.ServeJSON()
}

func (c *PropertyListingController) loadMoreError(status int, message string) {
	c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = map[string]string{"error": message}
	_ = c.ServeJSON()
}

func listingPageURL(filters listingFilters, cursor string, loadMore bool) string {
	query := filters.pageQuery()
	query.Set("cursor", cursor)
	if loadMore {
		query.Set("load_more", "1")
	}
	return (&url.URL{Path: "/refine", RawQuery: query.Encode()}).String()
}

func initialListingURL(filters listingFilters) string {
	query := filters.pageQuery()
	query.Set("initial", "1")
	return (&url.URL{Path: "/refine", RawQuery: query.Encode()}).String()
}

// Get serves one local property detail page using the listing API ID.
func (c *PropertyDetailsController) Get() {
	listingID := strings.TrimSpace(c.Ctx.Input.Param(":id"))
	if !validListingID(listingID) {
		writePageError(&c.Controller, http.StatusBadRequest, "Invalid property ID.")
		return
	}
	app := services.Get()
	if app == nil || app.Travel == nil {
		writePageError(&c.Controller, http.StatusServiceUnavailable, "Property details are unavailable.")
		return
	}

	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), propertyPageTimeout)
	defer cancel()

	listing, err := app.Travel.ListingDetails(ctx, listingID)
	if err != nil {
		log.Printf("[property-details] id=%q: %v", listingID, err)
		writePageError(&c.Controller, http.StatusBadGateway, "We could not load this property.")
		return
	}

	data := buildPropertyDetailsPageData(listing, c.Ctx.Request.URL.Query().Get("destination"))
	if err := renderLocalPropertyPage(&c.Controller, "templates/property/details.html", data, http.StatusOK); err != nil {
		log.Printf("[property-details] render error id=%q: %v", listingID, err)
		writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property details.")
	}
}

func parseListingFilters(values url.Values) (listingFilters, error) {
	destination := values.Get("search")
	if destination == "" {
		destination = values.Get("destination")
	}
	guests := values.Get("pax")
	if guests == "" {
		guests = values.Get("guests")
	}
	filters := listingFilters{
		destination:  strings.TrimSpace(destination),
		dateStart:    strings.TrimSpace(values.Get("dateStart")),
		dateEnd:      strings.TrimSpace(values.Get("dateEnd")),
		guests:       strings.TrimSpace(guests),
		minPrice:     strings.TrimSpace(values.Get("min_price")),
		maxPrice:     strings.TrimSpace(values.Get("max_price")),
		petFriendly:  strings.TrimSpace(values.Get("pet_friendly")),
		ecoFriendly:  strings.TrimSpace(values.Get("eco_friendly")),
		locationSlug: strings.TrimSpace(values.Get("location_slug")),
		locationID:   strings.TrimSpace(values.Get("location_id")),
		cursor:       strings.TrimSpace(values.Get("cursor")),
	}
	if len(filters.destination) > 200 {
		return listingFilters{}, fmt.Errorf("destination must be 200 characters or fewer")
	}
	if filters.locationSlug != "" {
		if !travel.ValidLocationSlug(filters.locationSlug) {
			return listingFilters{}, fmt.Errorf("invalid location_slug")
		}
		locationID, err := strconv.ParseUint(filters.locationID, 10, 64)
		if err != nil || locationID == 0 {
			return listingFilters{}, fmt.Errorf("location_id must be a positive integer when location_slug is set")
		}
	} else if filters.locationID != "" {
		return listingFilters{}, fmt.Errorf("location_id requires location_slug")
	}
	for name, date := range map[string]string{"dateStart": filters.dateStart, "dateEnd": filters.dateEnd} {
		if date == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return listingFilters{}, fmt.Errorf("%s must use YYYY-MM-DD format", name)
		}
	}
	if filters.dateStart != "" && filters.dateEnd != "" && filters.dateEnd < filters.dateStart {
		return listingFilters{}, fmt.Errorf("dateEnd cannot be before dateStart")
	}
	if filters.guests != "" {
		guests, err := strconv.Atoi(filters.guests)
		if err != nil || guests < 1 || guests > 50 {
			return listingFilters{}, fmt.Errorf("guests must be between 1 and 50")
		}
	}
	if filters.guests == "" && filters.destination != "" {
		filters.guests = "2"
	}
	for name, raw := range map[string]string{"min_price": filters.minPrice, "max_price": filters.maxPrice} {
		if raw == "" {
			continue
		}
		price, err := strconv.ParseFloat(raw, 64)
		if err != nil || price < 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			return listingFilters{}, fmt.Errorf("%s must be a non-negative number", name)
		}
	}
	if filters.minPrice != "" && filters.maxPrice != "" {
		minPrice, _ := strconv.ParseFloat(filters.minPrice, 64)
		maxPrice, _ := strconv.ParseFloat(filters.maxPrice, 64)
		if minPrice > maxPrice {
			return listingFilters{}, fmt.Errorf("minimum price cannot exceed maximum price")
		}
	}
	for name, value := range map[string]string{
		"pet_friendly": filters.petFriendly,
		"eco_friendly": filters.ecoFriendly,
	} {
		if value != "" && value != "true" && value != "false" {
			return listingFilters{}, fmt.Errorf("%s must be true or false", name)
		}
	}
	if len(filters.cursor) > 100 || strings.ContainsAny(filters.cursor, "\x00\r\n") {
		return listingFilters{}, fmt.Errorf("invalid cursor")
	}
	var err error
	filters.amenities, err = parseIDFilter(values["amenities"], ',')
	if err != nil {
		return listingFilters{}, fmt.Errorf("amenities: %w", err)
	}
	filters.propertyTypes, err = parseIDFilter(values["property_type"], '-')
	if err != nil {
		return listingFilters{}, fmt.Errorf("property_type: %w", err)
	}
	return filters, nil
}

func parseIDFilter(values []string, separator rune) ([]string, error) {
	ids := make([]string, 0, len(values))
	seen := make(map[string]struct{})
	for _, value := range values {
		for _, raw := range strings.Split(value, string(separator)) {
			id := strings.TrimSpace(raw)
			if id == "" {
				return nil, fmt.Errorf("IDs must be positive integers")
			}
			parsed, err := strconv.ParseInt(id, 10, 32)
			if err != nil || parsed <= 0 {
				return nil, fmt.Errorf("IDs must be positive 32-bit integers")
			}
			if _, exists := seen[id]; exists {
				return nil, fmt.Errorf("duplicate ID %s", id)
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		if len(ids) > 100 {
			return nil, fmt.Errorf("at most 100 IDs are allowed")
		}
	}
	return ids, nil
}

func (f listingFilters) apiQuery() url.Values {
	query := url.Values{
		"items": {"1"},
		"limit": {strconv.Itoa(propertyPageSize)},
	}
	if f.cursor != "" {
		query.Set("cursor", f.cursor)
	}
	if f.guests != "" {
		query.Set("guests", f.guests)
	}
	if f.minPrice != "" {
		query.Set("min_price", f.minPrice)
	}
	if f.maxPrice != "" {
		query.Set("max_price", f.maxPrice)
	}
	if f.petFriendly != "" {
		query.Set("pet_friendly", f.petFriendly)
	}
	if f.ecoFriendly != "" {
		query.Set("eco_friendly", f.ecoFriendly)
	}
	if len(f.amenities) > 0 {
		query.Set("amenities", strings.Join(f.amenities, ","))
	}
	if len(f.propertyTypes) > 0 {
		query.Set("property_type", strings.Join(f.propertyTypes, "-"))
	}
	return query
}

func getPropertyListings(ctx context.Context, client *travel.Client, filters listingFilters) (*travel.CategoryResponse, error) {
	if filters.locationSlug != "" {
		return client.GetListingsBySlug(ctx, filters.locationSlug, filters.locationID, filters.apiQuery())
	}
	return client.GetListings(ctx, filters.destination, filters.apiQuery())
}

func (f listingFilters) pageQuery() url.Values {
	query := url.Values{}
	if f.destination != "" {
		query.Set("search", f.destination)
	}
	if f.locationSlug != "" {
		query.Set("location_slug", f.locationSlug)
		query.Set("location_id", f.locationID)
	}
	if f.dateStart != "" {
		query.Set("dateStart", f.dateStart)
	}
	if f.dateEnd != "" {
		query.Set("dateEnd", f.dateEnd)
	}
	if f.guests != "" {
		query.Set("pax", f.guests)
	}
	if f.minPrice != "" {
		query.Set("min_price", f.minPrice)
	}
	if f.maxPrice != "" {
		query.Set("max_price", f.maxPrice)
	}
	if f.petFriendly != "" {
		query.Set("pet_friendly", f.petFriendly)
	}
	if f.ecoFriendly != "" {
		query.Set("eco_friendly", f.ecoFriendly)
	}
	if len(f.amenities) > 0 {
		query.Set("amenities", strings.Join(f.amenities, ","))
	}
	if len(f.propertyTypes) > 0 {
		query.Set("property_type", strings.Join(f.propertyTypes, "-"))
	}
	return query
}

func listingCanonicalRedirect(path, rawQuery string, values url.Values, filters listingFilters) string {
	legacyQuery := values.Has("destination") || values.Has("guests") || values.Has("dates")
	missingGuestCount := filters.destination != "" && !values.Has("pax")
	query := filters.pageQuery()
	if filters.cursor != "" {
		query.Set("cursor", filters.cursor)
	}
	encoded := encodeListingQuery(query)
	if path == "/refine" && !legacyQuery && !missingGuestCount && rawQuery == encoded {
		return ""
	}

	target := "/refine"
	if encoded != "" {
		target += "?" + encoded
	}
	return target
}

func encodeListingQuery(query url.Values) string {
	orderedKeys := []string{
		"search", "dateStart", "dateEnd", "pax",
		"min_price", "max_price", "pet_friendly", "eco_friendly",
		"amenities", "property_type", "location_slug", "location_id", "cursor",
	}
	var pairs []string
	for _, key := range orderedKeys {
		for _, value := range query[key] {
			pairs = append(pairs, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(pairs, "&")
}

func buildListingPageData(filters listingFilters) propertyListingPageData {
	selectedAmenities := make(map[string]bool, len(filters.amenities))
	for _, id := range filters.amenities {
		selectedAmenities[id] = true
	}
	selectedTypes := make(map[string]bool, len(filters.propertyTypes))
	for _, id := range filters.propertyTypes {
		selectedTypes[id] = true
	}
	amenities := make([]pageFilterOption, len(listingAmenityOptions))
	for i, option := range listingAmenityOptions {
		option.Selected = selectedAmenities[option.ID]
		amenities[i] = option
	}
	propertyTypes := make([]pageFilterOption, len(listingPropertyTypeOptions))
	for i, option := range listingPropertyTypeOptions {
		option.Selected = selectedTypes[option.ID]
		propertyTypes[i] = option
	}
	clearQuery := filters.pageQuery()
	clearQuery.Del("min_price")
	clearQuery.Del("max_price")
	clearQuery.Del("pet_friendly")
	clearQuery.Del("eco_friendly")
	clearQuery.Del("amenities")
	clearQuery.Del("property_type")
	clearURL := "/refine"
	if encoded := encodeListingQuery(clearQuery); encoded != "" {
		clearURL += "?" + encoded
	}
	guests := filters.guests
	if guests == "" {
		guests = "2"
	}
	dateRange := ""
	if filters.dateStart != "" && filters.dateEnd != "" {
		start, _ := time.Parse("2006-01-02", filters.dateStart)
		end, _ := time.Parse("2006-01-02", filters.dateEnd)
		dateRange = start.Format("Jan 2") + " - " + end.Format("Jan 2")
	} else if filters.dateStart != "" {
		dateRange = filters.dateStart
	} else if filters.dateEnd != "" {
		dateRange = filters.dateEnd
	}
	activeFilterCount := len(filters.amenities) + len(filters.propertyTypes)
	if filters.minPrice != "" || filters.maxPrice != "" {
		activeFilterCount++
	}
	if filters.petFriendly != "" {
		activeFilterCount++
	}
	if filters.ecoFriendly != "" {
		activeFilterCount++
	}
	return propertyListingPageData{
		PageTitle:         listingPageTitle(filters.destination),
		Destination:       filters.destination,
		DateStart:         filters.dateStart,
		DateEnd:           filters.dateEnd,
		DateRange:         dateRange,
		Guests:            guests,
		MinPrice:          filters.minPrice,
		MaxPrice:          filters.maxPrice,
		PetFriendly:       filters.petFriendly,
		EcoFriendly:       filters.ecoFriendly,
		LocationSlug:      filters.locationSlug,
		LocationID:        filters.locationID,
		Amenities:         amenities,
		PropertyTypes:     propertyTypes,
		ClearFiltersURL:   clearURL,
		HasDateRange:      dateRange != "",
		HasPriceFilter:    filters.minPrice != "" || filters.maxPrice != "",
		ActiveFilterCount: activeFilterCount,
	}
}

func buildPropertyDetailsPageData(listing *travel.Listing, destination string) propertyDetailsPageData {
	if listing == nil {
		return propertyDetailsPageData{}
	}
	property := listing.Property
	title := listing.DisplayTitle()
	propertyType := listing.DisplayType()
	location := strings.TrimSpace(listing.GeoInfo.City)
	if location == "" {
		breadcrumb := listing.DisplayBreadcrumb()
		if len(breadcrumb) > 0 {
			location = breadcrumb[len(breadcrumb)-1]
		} else {
			location = listing.DisplayLocation()
		}
	}
	headingTitle := propertyHeadingTitle(title, propertyType, location)
	score, hasScore := listing.DisplayReviewScore()
	reviewScore := ""
	if hasScore {
		reviewScore = strconv.FormatFloat(score, 'f', 1, 64)
	}
	reviewCount := listing.DisplayReviewCount()
	nightlyPrice, sevenNightPrice := listing.DisplayPriceBreakdown(7)
	partner := listing.DisplayPartner()
	shortDescription := strings.TrimSpace(property.ShortDescription)
	description := splitPropertyDescription(property.Description)
	if shortDescription != "" && strings.TrimSpace(property.Description) == shortDescription {
		shortDescription = ""
	}
	policies := make([]propertyPolicyData, 0, len(property.Policies))
	for _, policy := range property.Policies {
		title := strings.TrimSpace(policy.Title)
		if title == "" {
			title = strings.TrimSpace(policy.PolicyType)
		}
		if title == "" && strings.TrimSpace(policy.Details) == "" && policy.Allowed == nil {
			continue
		}
		display := propertyPolicyData{
			Title:   title,
			Details: strings.TrimSpace(policy.Details),
		}
		if policy.Allowed != nil {
			if *policy.Allowed {
				display.AllowedText = "Allowed"
			} else {
				display.AllowedText = "Not allowed"
			}
		}
		policies = append(policies, display)
	}
	propertyFeatures := make([]string, 0, 2)
	petFriendly := property.PetFriendly
	if petFriendly == nil {
		petFriendly = property.IsPetFriendly
	}
	if petFriendly != nil {
		if *petFriendly {
			propertyFeatures = append(propertyFeatures, "Pets allowed")
		} else {
			propertyFeatures = append(propertyFeatures, "Pets not allowed")
		}
	}
	ecoFriendly := property.EcoFriendly
	if ecoFriendly == nil {
		ecoFriendly = property.IsEcoFriendly
	}
	if ecoFriendly != nil {
		if *ecoFriendly {
			propertyFeatures = append(propertyFeatures, "Eco-friendly")
		} else {
			propertyFeatures = append(propertyFeatures, "Not marked eco-friendly")
		}
	}
	backURL := "/refine"
	if destination = strings.TrimSpace(destination); destination != "" {
		query := url.Values{"search": {destination}}
		backURL += "?" + query.Encode()
	}
	nearbyLocation := strings.TrimSpace(listing.GeoInfo.City)
	if len(listing.GeoInfo.Categories) > 0 {
		if breadcrumb := listing.DisplayBreadcrumb(); len(breadcrumb) > 0 {
			nearbyLocation = breadcrumb[len(breadcrumb)-1]
		}
	}
	nearbyURL := ""
	if nearbyLocation != "" {
		nearbyURL = "/refine?" + url.Values{"search": {nearbyLocation}}.Encode()
	}
	availabilityTitle := "Check Availability"
	if propertyType != "" {
		availabilityTitle = "Check " + propertyType + " Availability"
	}
	partnerURL := strings.TrimSpace(listing.DisplayURL())
	if partnerURL == "#" {
		partnerURL = ""
	}
	stars := make([]int, listing.DisplayStars())
	for i := range stars {
		stars[i] = i
	}
	return propertyDetailsPageData{
		ID:                listing.DisplayID(),
		Title:             title,
		HeadingTitle:      headingTitle,
		PageTitle:         headingTitle + " | Sparrow",
		Subtitle:          strings.TrimSpace(property.Subtitle),
		Breadcrumb:        propertyLocationBreadcrumbs(*listing),
		Images:            []string{"/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"},
		Stars:             stars,
		IsNew:             property.IsNew,
		HasReviewScore:    hasScore,
		ReviewScore:       reviewScore,
		ReviewCount:       reviewCount,
		ReviewCountText:   reviewCountLabel(reviewCount),
		Attributes:        listingAttributes(property.Counts),
		Amenities:         listing.DisplayAmenities(),
		AmenityGroups:     property.AmenityGroups,
		Description:       description,
		ShortDescription:  shortDescription,
		LicenseNumber:     strings.TrimSpace(property.LicenseNumber),
		RoomType:          strings.TrimSpace(property.RoomType),
		Beds:              property.Beds,
		Facilities:        property.Facilities,
		Policies:          policies,
		HasRoomInfo:       strings.TrimSpace(property.RoomType) != "" || len(property.Beds) > 0 || len(property.Facilities) > 0 || formatRoomSize(property.RoomSize) != "",
		PropertyFeatures:  propertyFeatures,
		RoomSize:          formatRoomSize(property.RoomSize),
		UpdatedAt:         strings.TrimSpace(property.UpdatedAt),
		NightlyPrice:      nightlyPrice,
		SevenNightPrice:   sevenNightPrice,
		AvailabilityTitle: availabilityTitle,
		PartnerName:       partner.Name,
		PartnerURL:        partnerURL,
		NearbyLocation:    nearbyLocation,
		NearbyURL:         nearbyURL,
		BackURL:           backURL,
	}
}

func propertyLocationBreadcrumbs(listing travel.Listing) []propertyBreadcrumbItem {
	names := listing.DisplayBreadcrumb()
	breadcrumbs := make([]propertyBreadcrumbItem, len(names))
	for i, name := range names {
		breadcrumbs[i].Name = name
		for _, category := range listing.GeoInfo.Categories {
			if !strings.EqualFold(strings.TrimSpace(category.Name), name) ||
				!travel.ValidLocationSlug(category.Slug) {
				continue
			}
			locationID, err := strconv.ParseUint(strings.TrimSpace(category.LocationID), 10, 64)
			if err != nil || locationID == 0 {
				continue
			}
			query := url.Values{
				"search":        {name},
				"pax":           {"2"},
				"location_slug": {category.Slug},
				"location_id":   {strconv.FormatUint(locationID, 10)},
			}
			breadcrumbs[i].URL = "/refine?" + encodeListingQuery(query)
		}
	}
	return breadcrumbs
}

func formatRoomSize(size float64) string {
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		return ""
	}
	return strconv.FormatFloat(size, 'f', -1, 64)
}

func splitPropertyDescription(description string) []string {
	paragraphs := strings.Split(strings.ReplaceAll(description, "\r\n", "\n"), "\n\n")
	result := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			result = append(result, paragraph)
		}
	}
	return result
}

func propertyHeadingTitle(title, propertyType, location string) string {
	title = strings.TrimSpace(title)
	if propertyType = strings.TrimSpace(propertyType); propertyType != "" {
		title += " | " + propertyType
	}
	if location = strings.TrimSpace(location); location != "" {
		title += " in " + location
	}
	return title
}

func listingAttributes(counts travel.ListingCounts) []string {
	var attributes []string
	if counts.Bedroom > 0 {
		attributes = append(attributes, countLabel(counts.Bedroom, "Bedroom", "Bedrooms"))
	}
	if counts.Bathroom > 0 {
		attributes = append(attributes, countLabel(counts.Bathroom, "Bathroom", "Bathrooms"))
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

func reviewCountLabel(n int) string {
	if n == 1 {
		return "(1 Review)"
	}
	return "(" + strconv.Itoa(n) + " Reviews)"
}

func validListingID(id string) bool {
	if id == "" || len(id) > 100 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func renderLocalPropertyPage(c *web.Controller, relativePath string, data any, status int) error {
	root, err := home.RepoRoot()
	if err != nil {
		return err
	}
	page, err := template.ParseFiles(filepath.Join(root, relativePath))
	if err != nil {
		return fmt.Errorf("parse local property template: %w", err)
	}
	var output bytes.Buffer
	if err := page.Execute(&output, data); err != nil {
		return fmt.Errorf("render local property template: %w", err)
	}
	title, bodyClass, extraCSS, extraJS, err := propertyPageDocumentAssets(data)
	if err != nil {
		return err
	}
	pageJSON, err := json.Marshal(pageRender.PageFragment{
		Head: pageRender.Head{Title: title},
		Body: pageRender.Body{Content: output.String(), Class: bodyClass},
	})
	if err != nil {
		return fmt.Errorf("marshal local property page fragment: %w", err)
	}
	var cdnClient *cdn.Client
	if app := services.Get(); app != nil {
		cdnClient = app.CDN
	}
	headerJSON, footerJSON, err := propertyPageShell(c.Ctx.Request.Context(), cdnClient)
	if err != nil {
		return err
	}
	html, err := pageRender.ComposeWithAssets(headerJSON, pageJSON, footerJSON, extraCSS, extraJS)
	if err != nil {
		return fmt.Errorf("compose local property page: %w", err)
	}
	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(status)
	if c.Ctx.Input.Method() != http.MethodHead {
		c.Ctx.Output.Body(html)
	}
	return nil
}

func listingPageTitle(destination string) string {
	if destination == "" {
		return "Find a stay | Sparrow"
	}
	return "Stays in " + destination + " | Sparrow"
}

func propertyPageDocumentAssets(data any) (string, string, []string, []string, error) {
	switch page := data.(type) {
	case propertyListingPageData:
		return page.PageTitle, "property-page listing-page", []string{
				"/static/css/home-overrides.css?v=13",
				"/static/css/property-pages.css?v=10",
			}, []string{
				"/static/js/home-interactions.js?v=9",
				"/static/js/property-listings.js?v=5",
			}, nil
	case propertyDetailsPageData:
		return page.PageTitle, "property-page", []string{
				"/static/css/property-pages.css?v=9",
			}, []string{
				"/static/js/home-interactions.js?v=9",
				"/static/js/property-details.js?v=2",
			}, nil
	default:
		return "", "", nil, nil, fmt.Errorf("unsupported local property page data %T", data)
	}
}

func propertyPageShell(ctx context.Context, client *cdn.Client) ([]byte, []byte, error) {
	headerJSON, err := json.Marshal(pageRender.HeaderFragment{
		Language: "en",
		SiteName: "Sparrow",
		Header: `<header class="property-site-header">
  <a class="property-brand" href="/" aria-label="Sparrow home">Sparrow<span> stays</span></a>
  <nav aria-label="Main navigation"><a href="/">Home</a><a href="/refine">Find a stay</a></nav>
</header>`,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal fallback property header: %w", err)
	}
	footerJSON, err := json.Marshal(pageRender.FooterFragment{
		Footer: `<footer class="property-site-footer">Sparrow stays <span>·</span> Prices and property information are provided by the listing partner.</footer>`,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal fallback property footer: %w", err)
	}

	if client == nil {
		return headerJSON, footerJSON, nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, propertyShellTimeout)
	defer cancel()
	for _, fragment := range client.FetchAll(fetchCtx, []string{"header", "footer"}) {
		if fragment.Err != nil {
			log.Printf("[property-page-shell] using fallback for %s: %v", fragment.Slug, fragment.Err)
			continue
		}
		switch fragment.Slug {
		case "header":
			var upstream pageRender.HeaderFragment
			if err := json.Unmarshal(fragment.Body, &upstream); err != nil || strings.TrimSpace(upstream.Header) == "" {
				log.Printf("[property-page-shell] using fallback for header: invalid upstream fragment")
				continue
			}
			headerJSON = fragment.Body
		case "footer":
			var upstream pageRender.FooterFragment
			if err := json.Unmarshal(fragment.Body, &upstream); err != nil || strings.TrimSpace(upstream.Footer) == "" {
				log.Printf("[property-page-shell] using fallback for footer: invalid upstream fragment")
				continue
			}
			footerJSON = fragment.Body
		}
	}
	return headerJSON, footerJSON, nil
}

func writePageError(c *web.Controller, status int, message string) {
	if status >= 500 && status <= 599 {
		log.Printf("[property-page] status=%d: %s", status, message)
		writeServerError(c, status)
		return
	}
	c.Ctx.Output.Header("Content-Type", "text/plain; charset=utf-8")
	c.Ctx.Output.SetStatus(status)
	c.Ctx.Output.Body([]byte(message))
}
