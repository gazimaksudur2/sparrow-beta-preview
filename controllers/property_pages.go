package controllers

import (
	"bytes"
	"context"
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

	"sparrowPresto/internal/home"
	"sparrowPresto/internal/travel"
	"sparrowPresto/services"
)

const (
	propertyPageTimeout = 20 * time.Second
	propertyPageSize    = 20
)

type PropertyListingController struct{ web.Controller }

type PropertyDetailsController struct{ web.Controller }

type listingFilters struct {
	destination   string
	dates         string
	guests        string
	minPrice      string
	maxPrice      string
	petFriendly   string
	ecoFriendly   string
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
	Destination     string
	Dates           string
	Guests          string
	MinPrice        string
	MaxPrice        string
	PetFriendly     string
	EcoFriendly     string
	Amenities       []pageFilterOption
	PropertyTypes   []pageFilterOption
	Count           int
	AverageRating   float64
	Cards           template.HTML
	HasCards        bool
	HasNextPage     bool
	NextPageURL     string
	ClearFiltersURL string
	HasDateNotice   bool
	PromptLocation  bool
	ErrorMessage    string
}

type propertyDetailsPageData struct {
	ID              string
	Title           string
	Type            string
	Breadcrumb      []string
	Images          []string
	Stars           []int
	HasReviewScore  bool
	ReviewScore     string
	ReviewCount     int
	ReviewCountText string
	Attributes      []string
	Amenities       []string
	NightlyPrice    string
	SevenNightPrice string
	PartnerName     string
	PartnerURL      string
	PetFriendly     bool
	HasPetPolicy    bool
	EcoFriendly     bool
	HasEcoPolicy    bool
	BackURL         string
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

	data := buildListingPageData(filters)
	if filters.destination == "" {
		data.PromptLocation = true
		if err := renderLocalPropertyPage(&c.Controller, "templates/property/listings.html", data, http.StatusOK); err != nil {
			log.Printf("[property-listings] render error: %v", err)
			writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property listings.")
		}
		return
	}

	app := services.Get()
	if app == nil || app.Travel == nil {
		writePageError(&c.Controller, http.StatusServiceUnavailable, "Property search is unavailable.")
		return
	}

	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), propertyPageTimeout)
	defer cancel()

	category, err := app.Travel.GetListings(ctx, filters.destination, filters.apiQuery())
	if err != nil {
		log.Printf("[property-listings] destination=%q: %v", filters.destination, err)
		data.ErrorMessage = "We could not load stays for this destination. Please try again."
		if renderErr := renderLocalPropertyPage(&c.Controller, "templates/property/listings.html", data, http.StatusBadGateway); renderErr != nil {
			log.Printf("[property-listings] render error: %v", renderErr)
			writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property listings.")
		}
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
		log.Printf("[property-listings] render cards destination=%q: %v", filters.destination, err)
		data.ErrorMessage = "We could not render stays for this destination."
		if renderErr := renderLocalPropertyPage(&c.Controller, "templates/property/listings.html", data, http.StatusInternalServerError); renderErr != nil {
			log.Printf("[property-listings] render error: %v", renderErr)
			writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property listings.")
		}
		return
	}

	data.Count = category.Result.Count
	data.AverageRating = category.Result.AverageRating
	data.Cards = template.HTML(cards)
	data.HasCards = len(listings) > 0
	if next := strings.TrimSpace(category.Result.NextCursor); next != "" {
		nextQuery := c.Ctx.Request.URL.Query()
		nextQuery.Set("cursor", next)
		data.NextPageURL = (&url.URL{Path: "/property-listings", RawQuery: nextQuery.Encode()}).String()
		data.HasNextPage = true
	}
	if err := renderLocalPropertyPage(&c.Controller, "templates/property/listings.html", data, http.StatusOK); err != nil {
		log.Printf("[property-listings] render error: %v", err)
		writePageError(&c.Controller, http.StatusInternalServerError, "Could not render property listings.")
	}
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
	filters := listingFilters{
		destination: strings.TrimSpace(values.Get("destination")),
		dates:       strings.TrimSpace(values.Get("dates")),
		guests:      strings.TrimSpace(values.Get("guests")),
		minPrice:    strings.TrimSpace(values.Get("min_price")),
		maxPrice:    strings.TrimSpace(values.Get("max_price")),
		petFriendly: strings.TrimSpace(values.Get("pet_friendly")),
		ecoFriendly: strings.TrimSpace(values.Get("eco_friendly")),
		cursor:      strings.TrimSpace(values.Get("cursor")),
	}
	if len(filters.destination) > 200 {
		return listingFilters{}, fmt.Errorf("destination must be 200 characters or fewer")
	}
	if len(filters.dates) > 200 || strings.ContainsAny(filters.dates, "\x00\r\n") {
		return listingFilters{}, fmt.Errorf("invalid dates")
	}
	if filters.guests != "" {
		guests, err := strconv.Atoi(filters.guests)
		if err != nil || guests < 1 || guests > 50 {
			return listingFilters{}, fmt.Errorf("guests must be between 1 and 50")
		}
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
	clearQuery := url.Values{}
	if filters.destination != "" {
		clearQuery.Set("destination", filters.destination)
	}
	if filters.dates != "" {
		clearQuery.Set("dates", filters.dates)
	}
	if filters.guests != "" {
		clearQuery.Set("guests", filters.guests)
	}
	clearURL := "/property-listings"
	if encoded := clearQuery.Encode(); encoded != "" {
		clearURL += "?" + encoded
	}
	guests := filters.guests
	if guests == "" {
		guests = "2"
	}
	return propertyListingPageData{
		Destination:     filters.destination,
		Dates:           filters.dates,
		Guests:          guests,
		MinPrice:        filters.minPrice,
		MaxPrice:        filters.maxPrice,
		PetFriendly:     filters.petFriendly,
		EcoFriendly:     filters.ecoFriendly,
		Amenities:       amenities,
		PropertyTypes:   propertyTypes,
		ClearFiltersURL: clearURL,
		HasDateNotice:   filters.dates != "",
	}
}

func buildPropertyDetailsPageData(listing *travel.Listing, destination string) propertyDetailsPageData {
	if listing == nil {
		return propertyDetailsPageData{}
	}
	score, hasScore := listing.DisplayReviewScore()
	reviewScore := ""
	if hasScore {
		reviewScore = strconv.FormatFloat(score, 'f', 1, 64)
	}
	reviewCount := listing.DisplayReviewCount()
	nightlyPrice, sevenNightPrice := listing.DisplayPriceBreakdown(7)
	partner := listing.DisplayPartner()
	petFriendly, hasPetPolicy := listing.Property.PetFriendly, listing.Property.PetFriendly != nil
	if !hasPetPolicy && listing.Property.IsPetFriendly != nil {
		petFriendly, hasPetPolicy = listing.Property.IsPetFriendly, true
	}
	ecoFriendly, hasEcoPolicy := listing.Property.EcoFriendly, listing.Property.EcoFriendly != nil
	if !hasEcoPolicy && listing.Property.IsEcoFriendly != nil {
		ecoFriendly, hasEcoPolicy = listing.Property.IsEcoFriendly, true
	}
	backURL := "/property-listings"
	if destination = strings.TrimSpace(destination); destination != "" {
		query := url.Values{"destination": {destination}}
		backURL += "?" + query.Encode()
	}
	stars := make([]int, listing.DisplayStars())
	for i := range stars {
		stars[i] = i
	}
	return propertyDetailsPageData{
		ID:              listing.DisplayID(),
		Title:           listing.DisplayTitle(),
		Type:            listing.DisplayType(),
		Breadcrumb:      listing.DisplayBreadcrumb(),
		Images:          []string{"/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"},
		Stars:           stars,
		HasReviewScore:  hasScore,
		ReviewScore:     reviewScore,
		ReviewCount:     reviewCount,
		ReviewCountText: reviewCountLabel(reviewCount),
		Attributes:      listingAttributes(listing.Property.Counts),
		Amenities:       listing.DisplayAmenities(),
		NightlyPrice:    nightlyPrice,
		SevenNightPrice: sevenNightPrice,
		PartnerName:     partner.Name,
		PartnerURL:      listing.DisplayURL(),
		PetFriendly:     petFriendly != nil && *petFriendly,
		HasPetPolicy:    hasPetPolicy,
		EcoFriendly:     ecoFriendly != nil && *ecoFriendly,
		HasEcoPolicy:    hasEcoPolicy,
		BackURL:         backURL,
	}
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
	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(status)
	if c.Ctx.Input.Method() != http.MethodHead {
		c.Ctx.Output.Body(output.Bytes())
	}
	return nil
}

func writePageError(c *web.Controller, status int, message string) {
	c.Ctx.Output.Header("Content-Type", "text/plain; charset=utf-8")
	c.Ctx.Output.SetStatus(status)
	c.Ctx.Output.Body([]byte(message))
}
