package controllers

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"sparrowPresto/internal/home"
	"sparrowPresto/internal/travel"
)

func TestParseListingFiltersBuildsCategoryQuery(t *testing.T) {
	values := url.Values{
		"destination":   {"San Francisco"},
		"dates":         {"Dec 23 - Dec 30"},
		"guests":        {"3"},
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
	if query.Has("dates") {
		t.Fatalf("unsupported filters were sent to API: %v", query)
	}

	page := buildListingPageData(filters)
	if !page.HasDateNotice || page.Destination != "San Francisco" {
		t.Fatalf("page state = %#v", page)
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
				Title:   "Demo Hotel",
				Images:  []string{"/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"},
				BackURL: "/property-listings?destination=San+Francisco",
			},
			want: "Demo Hotel",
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
			Counts:       travel.ListingCounts{Bedroom: 2, Bathroom: 1, Reviews: 370, Occupancy: 3},
		},
		Partner: travel.ListingPartner{
			Name: "Booking.com",
			URL:  "https://www.booking.com/hotel/example",
		},
	}

	data := buildPropertyDetailsPageData(listing, "San Francisco")
	if data.Title != "Demo Hotel" || data.Type != "Hotel" || data.ReviewScore != "8.5" {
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
	for i, image := range data.Images {
		if image != fmt.Sprintf("/images/%d.jpg", i+1) {
			t.Errorf("gallery image %d = %q", i, image)
		}
	}
}
