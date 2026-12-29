package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sparrowPresto/internal/cache"
	"sparrowPresto/internal/cdn"
	"sparrowPresto/internal/home"
	pageRender "sparrowPresto/internal/render"
	"sparrowPresto/internal/travel"
)

func TestParseListingFiltersBuildsCategoryQuery(t *testing.T) {
	values := url.Values{
		"search":        {"San Francisco"},
		"dateStart":     {"2026-12-23"},
		"dateEnd":       {"2026-12-30"},
		"pax":           {"3"},
		"min_price":     {"100.5"},
		"max_price":     {"250"},
		"pet_friendly":  {"true"},
		"eco_friendly":  {"false"},
		"amenities":     {"10", "15"},
		"property_type": {"1", "7"},
		"cursor":        {"CAT-DEMO-NEXT-2"},
	}
	filters, err := parseListingFilters(values)
	if err != nil {
		t.Fatal(err)
	}
	query := filters.apiQuery()
	for key, want := range map[string]string{
		"items":         "1",
		"limit":         "9",
		"guests":        "3",
		"min_price":     "100.5",
		"max_price":     "250",
		"pet_friendly":  "true",
		"eco_friendly":  "false",
		"amenities":     "10,15",
		"property_type": "1-7",
		"cursor":        "CAT-DEMO-NEXT-2",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{"dates", "dateStart", "dateEnd", "search", "pax"} {
		if query.Has(key) {
			t.Errorf("unsupported search field %q was sent to API: %v", key, query)
		}
	}

	page := buildListingPageData(filters)
	if !page.HasDateRange || page.Destination != "San Francisco" || page.DateRange != "Dec 23 - Dec 30" {
		t.Fatalf("page state = %#v", page)
	}
	if got := page.ClearFiltersURL; got != "/refine?search=San+Francisco&dateStart=2026-12-23&dateEnd=2026-12-30&pax=3" {
		t.Errorf("clear URL = %q", got)
	}
	pageQuery := filters.pageQuery()
	if pageQuery.Get("search") != "San Francisco" || pageQuery.Get("dateStart") != "2026-12-23" || pageQuery.Get("pax") != "3" {
		t.Errorf("page query lost canonical search values: %v", pageQuery)
	}
	if !page.Amenities[5].Selected || !page.PropertyTypes[0].Selected || !page.PropertyTypes[6].Selected {
		t.Fatal("selected amenity or property type was not preserved")
	}
	loadMoreURL, err := url.Parse(listingPageURL(filters, "CAT-NEXT-3", true))
	if err != nil {
		t.Fatal(err)
	}
	if loadMoreURL.Path != "/refine" || loadMoreURL.Query().Get("load_more") != "1" ||
		loadMoreURL.Query().Get("cursor") != "CAT-NEXT-3" ||
		loadMoreURL.Query().Get("search") != "San Francisco" ||
		loadMoreURL.Query().Get("amenities") != "10,15" {
		t.Errorf("load more URL lost cursor or filters: %s", loadMoreURL)
	}
	initialURL, err := url.Parse(initialListingURL(filters))
	if err != nil {
		t.Fatal(err)
	}
	if initialURL.Path != "/refine" || initialURL.Query().Get("initial") != "1" ||
		initialURL.Query().Get("search") != "San Francisco" ||
		initialURL.Query().Get("amenities") != "10,15" ||
		initialURL.Query().Get("property_type") != "1-7" {
		t.Errorf("initial listing URL lost filters: %s", initialURL)
	}
}

func TestParseListingFiltersRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
	}{
		{"guest range", url.Values{"guests": {"51"}}},
		{"invalid check-in date", url.Values{"dateStart": {"Dec 26"}}},
		{"check-out before check-in", url.Values{"dateStart": {"2026-12-30"}, "dateEnd": {"2026-12-26"}}},
		{"negative price", url.Values{"min_price": {"-1"}}},
		{"reversed price range", url.Values{"min_price": {"300"}, "max_price": {"200"}}},
		{"invalid boolean", url.Values{"pet_friendly": {"yes"}}},
		{"duplicate amenities", url.Values{"amenities": {"10", "10"}}},
		{"bad property type", url.Values{"property_type": {"1-x"}}},
		{"bad location slug", url.Values{"search": {"Istanbul"}, "location_slug": {"turkey/../istanbul"}, "location_id": {"123"}}},
		{"missing location ID", url.Values{"search": {"Istanbul"}, "location_slug": {"turkey/istanbul"}}},
		{"location ID without slug", url.Values{"search": {"Istanbul"}, "location_id": {"123"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseListingFilters(test.values); err == nil {
				t.Fatal("expected invalid filter error")
			}
		})
	}
}

func TestLocationSlugFiltersStayOnTheAPICategory(t *testing.T) {
	filters, err := parseListingFilters(url.Values{
		"search":        {"Istanbul"},
		"pax":           {"2"},
		"location_slug": {"turkey/istanbul"},
		"location_id":   {"123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	query := filters.pageQuery()
	if query.Get("location_slug") != "turkey/istanbul" || query.Get("location_id") != "123" {
		t.Fatalf("page query lost category location: %v", query)
	}
	for _, pageURL := range []string{
		listingPageURL(filters, "NEXT-1", true),
		initialListingURL(filters),
	} {
		parsed, err := url.Parse(pageURL)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Query().Get("location_slug") != "turkey/istanbul" ||
			parsed.Query().Get("location_id") != "123" {
			t.Errorf("listing URL lost category location: %s", pageURL)
		}
	}
}

func TestListingCanonicalRedirect(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		query url.Values
		raw   string
		want  string
	}{
		{
			name:  "legacy path and query names",
			path:  "/property-listings",
			query: url.Values{"destination": {"Turkey"}, "guests": {"2"}},
			want:  "/refine?search=Turkey&pax=2",
		},
		{
			name:  "canonical path adds default guests",
			path:  "/refine",
			query: url.Values{"search": {"Turkey"}},
			want:  "/refine?search=Turkey&pax=2",
		},
		{
			name:  "canonical path orders parameters consistently",
			path:  "/refine",
			query: url.Values{"search": {"Turkey"}, "pax": {"2"}},
			raw:   "pax=2&search=Turkey",
			want:  "/refine?search=Turkey&pax=2",
		},
		{
			name:  "already canonical URL",
			path:  "/refine",
			query: url.Values{"search": {"Turkey"}, "pax": {"2"}},
			raw:   "search=Turkey&pax=2",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filters, err := parseListingFilters(test.query)
			if err != nil {
				t.Fatal(err)
			}
			raw := test.raw
			if raw == "" {
				raw = test.query.Encode()
			}
			if got := listingCanonicalRedirect(test.path, raw, test.query, filters); got != test.want {
				t.Errorf("redirect = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPropertyPageShellUsesUpstreamOnlyForHTTP200Fragments(t *testing.T) {
	tests := []struct {
		name         string
		headerStatus int
		footerStatus int
		wantHeader   string
		wantFooter   string
	}{
		{
			name:         "upstream shell",
			headerStatus: http.StatusOK,
			footerStatus: http.StatusOK,
			wantHeader:   "upstream header",
			wantFooter:   "upstream footer",
		},
		{
			name:         "non-200 fragments use defaults",
			headerStatus: http.StatusCreated,
			footerStatus: http.StatusNotFound,
			wantHeader:   "property-site-header",
			wantFooter:   "property-site-footer",
		},
		{
			name:         "fallback only for missing fragment",
			headerStatus: http.StatusOK,
			footerStatus: http.StatusNotFound,
			wantHeader:   "upstream header",
			wantFooter:   "property-site-footer",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/header.json":
					w.WriteHeader(test.headerStatus)
					if test.headerStatus == http.StatusOK {
						_, _ = w.Write([]byte(`{"header":"<header>upstream header</header>"}`))
					}
				case "/footer.json":
					w.WriteHeader(test.footerStatus)
					if test.footerStatus == http.StatusOK {
						_, _ = w.Write([]byte(`{"footer":"<footer>upstream footer</footer>"}`))
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			headerJSON, footerJSON, err := propertyPageShell(
				context.Background(),
				cdn.NewClient(server.URL, cache.NewTTLLRU(2, time.Minute)),
			)
			if err != nil {
				t.Fatal(err)
			}
			var header pageRender.HeaderFragment
			if err := json.Unmarshal(headerJSON, &header); err != nil {
				t.Fatal(err)
			}
			var footer pageRender.FooterFragment
			if err := json.Unmarshal(footerJSON, &footer); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(header.Header, test.wantHeader) {
				t.Errorf("header = %q, want to contain %q", header.Header, test.wantHeader)
			}
			if !strings.Contains(footer.Footer, test.wantFooter) {
				t.Errorf("footer = %q, want to contain %q", footer.Footer, test.wantFooter)
			}
		})
	}
}

func TestLocalPropertyTemplatesRender(t *testing.T) {
	root, err := home.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path string
		data any
		want string
	}{
		{
			path: "templates/property/listings.html",
			data: propertyListingPageData{
				Destination:    "San Francisco",
				Guests:         "2",
				LocationSlug:   "usa/california/san-francisco",
				LocationID:     "178305",
				InitialLoadURL: "/refine?initial=1&search=San+Francisco",
			},
			want: `data-listings-skeleton`,
		},
		{
			path: "templates/property/details.html",
			data: propertyDetailsPageData{
				Title:            "Demo Hotel",
				HeadingTitle:     "Demo Hotel | Hotel in San Francisco",
				Subtitle:         "2 Bedroom Hotel in Fisherman's Wharf, San Francisco",
				Images:           []string{"/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"},
				Stars:            []int{0, 1, 2, 3},
				IsNew:            true,
				HasReviewScore:   true,
				ReviewScore:      "8.5",
				ReviewCount:      12,
				ReviewCountText:  "12 reviews",
				Attributes:       []string{"3 Bedrooms", "2 Bathrooms", "6 Guests"},
				ShortDescription: "A welcoming hotel by the waterfront.",
				Description:      []string{"A detailed partner-provided description."},
				Amenities:        []string{"Internet", "Parking"},
				AmenityGroups: []travel.ListingAmenityGroup{
					{Category: "Internet", Items: []travel.ListingAmenity{{Name: "Wi-Fi"}}},
				},
				Policies:      []propertyPolicyData{{Title: "Pet policy", Details: "Pets are permitted."}},
				LicenseNumber: "LIC-123",
				HasRoomInfo:   true,
				Breadcrumb: []propertyBreadcrumbItem{
					{Name: "Istanbul", URL: "/refine?search=Istanbul&pax=2&location_slug=turkey%2Fistanbul&location_id=331"},
					{Name: "Sultanahmet", URL: "/refine?search=Sultanahmet&pax=2&location_slug=turkey%2Fistanbul%2Fsultanahmet&location_id=901"},
				},
				RoomType:          "Hotel room",
				Beds:              []travel.ListingBed{{BedType: "Queen", Quantity: 1}},
				Facilities:        []travel.ListingFacility{{Category: "Bathroom", Items: []string{"Shower"}}},
				BackURL:           "/refine?search=San+Francisco",
				AvailabilityTitle: "Check Hotel Availability",
				NightlyPrice:      "$205",
				SevenNightPrice:   "$1,435",
				PartnerName:       "Booking.com",
				PartnerURL:        "https://www.booking.com/hotel/example",
				NearbyLocation:    "San Francisco",
				NearbyURL:         "/refine?search=San+Francisco",
			},
			want: "2 Bedroom Hotel in Fisherman&#39;s Wharf, San Francisco",
		},
	}
	for _, test := range tests {
		t.Run(filepath.Base(test.path), func(t *testing.T) {
			page, err := template.ParseFiles(filepath.Join(root, test.path))
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := page.Execute(&output, test.data); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), test.want) {
				t.Fatalf("rendered page missing %q", test.want)
			}
			if test.path == "templates/property/details.html" {
				layoutIndex := strings.Index(output.String(), `class="detail-page-layout"`)
				primaryIndex := strings.Index(output.String(), `class="detail-primary-content"`)
				titleIndex := strings.Index(output.String(), "<h1>Demo Hotel | Hotel in San Francisco</h1>")
				metadataIndex := strings.Index(output.String(), `class="detail-heading-meta"`)
				galleryIndex := strings.Index(output.String(), `class="detail-gallery"`)
				primaryEnd := strings.Index(output.String(), "</div>\n      <aside class=\"detail-booking-sidebar\">")
				if layoutIndex < 0 || primaryIndex <= layoutIndex ||
					titleIndex <= primaryIndex || metadataIndex <= titleIndex ||
					galleryIndex <= metadataIndex || primaryEnd <= galleryIndex {
					t.Fatal("title, gallery, and details must share the main column beside the availability sidebar")
				}
				for _, value := range []string{
					"8.5", "12 reviews", "3 Bedrooms", "2 Bathrooms", "6 Guests",
					"A welcoming hotel by the waterfront.", "A detailed partner-provided description.",
					"Facility overview", "Wi-Fi", "Pet policy", "Pets are permitted.", "LIC-123",
					"Room arrangement", "Hotel room", "Queen bed", "Shower",
					"data-open-photo-viewer", `id="property-photo-viewer"`,
					"Check Hotel Availability", "Nightly rates from", "$205", "USD per night", "Price Details",
					"$1,435", "Check Availability", "Booking.com", "Not the right fit?",
				} {
					if !strings.Contains(output.String(), value) {
						t.Errorf("rendered details page missing metadata %q", value)
					}
				}
				for _, value := range []string{
					`href="/refine?search=Istanbul&amp;pax=2&amp;location_slug=turkey%2Fistanbul&amp;location_id=331">Istanbul</a>`,
					`href="/refine?search=Sultanahmet&amp;pax=2&amp;location_slug=turkey%2Fistanbul%2Fsultanahmet&amp;location_id=901">Sultanahmet</a>`,
				} {
					if !strings.Contains(output.String(), value) {
						t.Errorf("details page omitted linked location breadcrumb %q", value)
					}
				}
				if strings.Contains(output.String(), "The Green Pineapple") {
					t.Error("details template rendered hard-coded sample property content")
				}
				for _, image := range []string{`src="/images/1.jpg"`, `src="/images/2.jpg"`, `src="/images/3.jpg"`, `src="/images/4.jpg"`} {
					if !strings.Contains(output.String(), image) {
						t.Errorf("photo viewer is missing local photo %s", image)
					}
				}
			}
			if test.path == "templates/property/listings.html" {
				// if !strings.Contains(output.String(), "API data updated 2026-12-22T06:31:18Z") {
				// 	t.Error("listing page omitted the API data timestamp")
				// }
				if !strings.Contains(output.String(), `id="listing-load-more"`) ||
					!strings.Contains(output.String(), `data-initial-load-url=`) ||
					!strings.Contains(output.String(), `initial=1`) ||
					!strings.Contains(output.String(), `class="listing-skeleton-card"`) ||
					!strings.Contains(output.String(), `data-load-more-loading hidden`) ||
					!strings.Contains(output.String(), `class="listing-loading-spinner"`) ||
					!strings.Contains(output.String(), `name="location_slug" type="hidden" value="usa/california/san-francisco"`) ||
					!strings.Contains(output.String(), `name="location_id" type="hidden" value="178305"`) ||
					!strings.Contains(output.String(), `id="property-listing-cards"`) {
					t.Error("listing page omitted cursor-driven lazy-load controls or loading UI")
				}
				mainClose := strings.Index(output.String(), "</main>")
				modalStart := strings.Index(output.String(), `<div class="filter-modal-backdrop"`)
				if mainClose < 0 || modalStart < mainClose {
					t.Fatal("listing main container must close before the filter modal and upstream footer")
				}
			}
			if test.path == "templates/property/details.html" &&
				(!strings.Contains(output.String(), `aria-controls="detail-description-copy"`) ||
					!strings.Contains(output.String(), ">Show more</button>")) {
				t.Fatal("property description must render its show-more control")
			}
		})
	}
}

func TestBuildPropertyDetailsPageDataUsesAPIFieldsAndLocalGallery(t *testing.T) {
	petFriendly := true
	ecoFriendly := false
	listing := &travel.Listing{
		ID: "CAT-DEMO-WHARF-0001",
		GeoInfo: travel.ListingGeoInfo{
			City: "San Francisco",
			Categories: []travel.GeoCategory{
				{Name: "California", Type: "state"},
				{Name: "San Francisco", Type: "city"},
			},
		},
		Property: travel.ListingProperty{
			PropertyName:     "Demo Hotel",
			PropertyType:     "Hotel",
			FeatureImage:     "dummy-api-image",
			LicenseNumber:    "LIC-123",
			IsNew:            true,
			Subtitle:         "2 Bedroom Hotel in Fisherman's Wharf, San Francisco",
			ShortDescription: "A welcoming hotel by the waterfront.",
			Description:      "First partner paragraph.\n\nSecond partner paragraph.",
			RoomType:         "Hotel room",
			RoomSize:         440,
			UpdatedAt:        "2026-12-22T00:00:00+00:00",
			Price:            205.0,
			ReviewScore:      8.5,
			StarRating:       4,
			PetFriendly:      &petFriendly,
			EcoFriendly:      &ecoFriendly,
			TopAmenities:     []string{"Internet", "Parking"},
			AmenityGroups:    []travel.ListingAmenityGroup{{Category: "Internet", Items: []travel.ListingAmenity{{ID: "7", Name: "Wi-Fi"}}}},
			Beds:             []travel.ListingBed{{BedType: "Queen", Quantity: 1}},
			Facilities:       []travel.ListingFacility{{Category: "Bathroom", Items: []string{"Shower"}}},
			Policies: []travel.ListingPolicy{
				{Title: "Pet policy", Details: "Pets are permitted.", Allowed: &petFriendly},
				{Title: "Quiet hours", Details: "Quiet hours apply.", Allowed: &ecoFriendly},
			},
			Counts: travel.ListingCounts{Bedroom: 2, Bathroom: 2, Reviews: 370, Occupancy: 3},
		},
		Partner: travel.ListingPartner{
			Name: "Booking.com",
			URL:  "https://www.booking.com/hotel/example",
		},
	}

	data := buildPropertyDetailsPageData(listing, "San Francisco")
	if data.Title != "Demo Hotel" || data.HeadingTitle != "Demo Hotel | Hotel in San Francisco" ||
		data.PageTitle != "Demo Hotel | Hotel in San Francisco | Sparrow" ||
		data.ReviewScore != "8.5" {
		t.Fatalf("detail data = %#v", data)
	}
	if data.NightlyPrice != "$205" || data.SevenNightPrice != "$1,435" {
		t.Fatalf("price data = %q / %q", data.NightlyPrice, data.SevenNightPrice)
	}
	if data.AvailabilityTitle != "Check Hotel Availability" ||
		data.NearbyLocation != "San Francisco" ||
		data.NearbyURL != "/refine?search=San+Francisco" {
		t.Fatalf("availability sidebar data = %#v", data)
	}
	if got := strings.Join(data.PropertyFeatures, ", "); got != "Pets allowed, Not marked eco-friendly" {
		t.Fatalf("property feature data = %q", got)
	}
	if data.Subtitle != "2 Bedroom Hotel in Fisherman's Wharf, San Francisco" ||
		data.ShortDescription != "A welcoming hotel by the waterfront." ||
		strings.Join(data.Description, "|") != "First partner paragraph.|Second partner paragraph." {
		t.Fatalf("description data = %#v", data)
	}
	if data.LicenseNumber != "LIC-123" || data.RoomType != "Hotel room" || data.RoomSize != "440" ||
		data.UpdatedAt != "2026-12-22T00:00:00+00:00" || !data.IsNew || !data.HasRoomInfo {
		t.Fatalf("property detail data = %#v", data)
	}
	if len(data.AmenityGroups) != 1 || data.AmenityGroups[0].Items[0].Name != "Wi-Fi" ||
		len(data.Beds) != 1 || len(data.Facilities) != 1 || len(data.Policies) != 2 ||
		data.Policies[0].AllowedText != "Allowed" || data.Policies[1].AllowedText != "Not allowed" {
		t.Fatalf("grouped property detail data = %#v", data)
	}
	if data.PartnerName != "Booking.com" || data.PartnerURL != "https://www.booking.com/hotel/example" {
		t.Fatalf("partner data = %#v", data)
	}
	if got := strings.Join(data.Attributes, ", "); got != "2 Bedrooms, 2 Bathrooms, 3 Guests" {
		t.Errorf("detail attributes = %q", got)
	}
	if data.BackURL != "/refine?search=San+Francisco" {
		t.Errorf("back URL = %q", data.BackURL)
	}
	for i, image := range data.Images {
		if image != fmt.Sprintf("/images/%d.jpg", i+1) {
			t.Errorf("gallery image %d = %q", i, image)
		}
	}
}

func TestPropertyLocationBreadcrumbsLinkToCategoryListings(t *testing.T) {
	listing := travel.Listing{
		GeoInfo: travel.ListingGeoInfo{
			City: "Istanbul",
			Categories: []travel.GeoCategory{
				{LocationID: "792", Name: "Turkey", Slug: "turkey", Type: "country"},
				{LocationID: "331", Name: "Istanbul", Slug: "turkey/istanbul", Type: "city"},
				{LocationID: "901", Name: "Sultanahmet", Slug: "turkey/istanbul/sultanahmet", Type: "neighborhood"},
			},
		},
	}
	breadcrumbs := propertyLocationBreadcrumbs(listing)
	if len(breadcrumbs) != 2 {
		t.Fatalf("breadcrumbs = %#v, want city and neighborhood", breadcrumbs)
	}
	if breadcrumbs[0].Name != "Istanbul" ||
		breadcrumbs[0].URL != "/refine?search=Istanbul&pax=2&location_slug=turkey%2Fistanbul&location_id=331" {
		t.Errorf("city breadcrumb = %#v", breadcrumbs[0])
	}
	if breadcrumbs[1].Name != "Sultanahmet" ||
		breadcrumbs[1].URL != "/refine?search=Sultanahmet&pax=2&location_slug=turkey%2Fistanbul%2Fsultanahmet&location_id=901" {
		t.Errorf("neighborhood breadcrumb = %#v", breadcrumbs[1])
	}
}
