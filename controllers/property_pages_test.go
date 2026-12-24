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
		"limit":         "20",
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
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseListingFilters(test.values); err == nil {
				t.Fatal("expected invalid filter error")
			}
		})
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
				Destination: "San Francisco",
				Guests:      "2",
				Cards:       template.HTML(`<article class="test-card">Local card</article>`),
				HasCards:    true,
				Count:       1,
			},
			want: `<article class="test-card">Local card</article>`,
		},
		{
			path: "templates/property/details.html",
			data: propertyDetailsPageData{
				Title:           "Demo Hotel",
				HeadingTitle:    "Demo Hotel | Hotel in San Francisco",
				Images:          []string{"/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"},
				Stars:           []int{0, 1, 2, 3},
				HasReviewScore:  true,
				ReviewScore:     "8.5",
				ReviewCount:     12,
				ReviewCountText: "12 reviews",
				Attributes:      []string{"3 Bedrooms", "2 Bathrooms", "6 Guests"},
				BackURL:         "/refine?search=San+Francisco",
			},
			want: "3 Bedroom House in Pupukea, Haleiwa",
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
				titleIndex := strings.Index(output.String(), "<h1>Demo Hotel | Hotel in San Francisco</h1>")
				metadataIndex := strings.Index(output.String(), `class="detail-heading-meta"`)
				galleryIndex := strings.Index(output.String(), `class="detail-gallery"`)
				if titleIndex < 0 || metadataIndex <= titleIndex || galleryIndex <= metadataIndex {
					t.Fatal("property title and metadata must render above the photo gallery")
				}
				for _, value := range []string{"8.5", "12 reviews", "3 Bedrooms", "2 Bathrooms", "6 Guests"} {
					if !strings.Contains(output.String(), value) {
						t.Errorf("rendered details page missing metadata %q", value)
					}
				}
			}
			if test.path == "templates/property/listings.html" {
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
			PropertyName: "Demo Hotel",
			PropertyType: "Hotel",
			FeatureImage: "dummy-api-image",
			Price:        205.0,
			ReviewScore:  8.5,
			StarRating:   4,
			PetFriendly:  &petFriendly,
			EcoFriendly:  &ecoFriendly,
			TopAmenities: []string{"Internet", "Parking"},
			Counts:       travel.ListingCounts{Bedroom: 2, Bathroom: 2, Reviews: 370, Occupancy: 3},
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
	if !data.PetFriendly || !data.HasPetPolicy || data.EcoFriendly || !data.HasEcoPolicy {
		t.Fatalf("policy data = %#v", data)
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
