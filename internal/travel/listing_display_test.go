package travel

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Trimmed from a real /category/details item (Items[].Property / Partner / GeoInfo).
const sampleCategoryJSON = `{
  "Result": {
    "Count": 2,
    "Items": [
      {
        "ID": "BC-9967917",
        "GeoInfo": {
          "Categories": [
            {"Name": "USA", "Slug": "usa", "Type": "country"},
            {"Name": "Florida", "Slug": "usa/florida", "Type": "state"},
            {"Name": "Fort Walton Beach - Destin", "Slug": "usa/florida/fort-walton-beach-destin", "Type": "region"},
            {"Name": "Holiday Isle", "Slug": "usa/florida/destin/holiday-isle", "Type": "neighborhood"}
          ],
          "City": "Destin",
          "Display": "Destin, FL, USA"
        },
        "Property": {
          "TopAmenities": ["Private Beach", "Oceanfront", "Pool", "Ocean View"],
          "Counts": {"Bedroom": 3, "Bathroom": 2, "Reviews": 9, "Occupancy": 8},
          "FeatureImage": "shoreline-towers-2086-us-destin-bc-9967917-0.jpg",
          "Price": 1353.88,
          "PropertyName": "Shoreline Towers 2086",
          "PropertyType": "House",
          "ReviewScore": 10,
          "StarRating": 3
        },
        "Partner": {"ID": "9967917", "URL": "https://www.booking.com/hotel/us/shoreline-towers-2086-destin.html?aid=x"}
      },
      {
        "ID": "BC-14316049",
        "GeoInfo": {
          "Categories": [
            {"Name": "USA", "Type": "country"},
            {"Name": "Florida", "Type": "state"},
            {"Name": "Destin", "Type": "city"}
          ],
          "City": "Destin"
        },
        "Property": {"Counts": {"Reviews": 0}, "Price": 268, "PropertyName": "Family Tides", "ReviewScore": 0},
        "Partner": {"URL": "https://www.vrbo.com/123"}
      }
    ]
  },
  "Success": true
}`

func decodeSample(t *testing.T) []Listing {
	t.Helper()
	var cat CategoryResponse
	if err := json.Unmarshal([]byte(sampleCategoryJSON), &cat); err != nil {
		t.Fatalf("decode: %v", err)
	}
	items := cat.Result.Listings()
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	return items
}

func TestDecodeCategoryItemFields(t *testing.T) {
	l := decodeSample(t)[0]
	if got := l.DisplayStars(); got != 3 {
		t.Errorf("stars = %d, want 3", got)
	}
	if score, ok := l.DisplayReviewScore(); !ok || score != 10 {
		t.Errorf("score = %v,%v want 10,true", score, ok)
	}
	if got := l.DisplayReviewCount(); got != 9 {
		t.Errorf("reviews = %d, want 9", got)
	}
	if got := l.DisplayPrice(); got != "From $1,354" {
		t.Errorf("price = %q, want From $1,354", got)
	}
}

func TestDisplayBreadcrumb(t *testing.T) {
	items := decodeSample(t)
	// Neighborhood without a city category: City is inserted as the parent;
	// country and region levels are dropped.
	if got, want := items[0].DisplayBreadcrumb(), []string{"Destin", "Holiday Isle"}; !reflect.DeepEqual(got, want) {
		t.Errorf("neighborhood crumbs = %v, want %v", got, want)
	}
	// State > city.
	if got, want := items[1].DisplayBreadcrumb(), []string{"Florida", "Destin"}; !reflect.DeepEqual(got, want) {
		t.Errorf("city crumbs = %v, want %v", got, want)
	}

	// No categories: falls back to the single display string.
	fb := Listing{GeoInfo: ListingGeoInfo{Display: "Destin, FL, USA"}}
	if got, want := fb.DisplayBreadcrumb(), []string{"Destin, FL, USA"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fallback crumbs = %v, want %v", got, want)
	}
	if got := (Listing{}).DisplayBreadcrumb(); got != nil {
		t.Errorf("empty crumbs = %v, want nil", got)
	}

	// Consecutive duplicates collapse (Nara > Nara).
	dup := Listing{GeoInfo: ListingGeoInfo{Categories: []GeoCategory{
		{Name: "Nara", Type: "state"}, {Name: "Nara", Type: "city"},
	}}}
	if got, want := dup.DisplayBreadcrumb(), []string{"Nara"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dup crumbs = %v, want %v", got, want)
	}
}

func TestDisplayPartner(t *testing.T) {
	cases := []struct {
		name string
		l    Listing
		want PartnerBrand
	}{
		{"booking", Listing{Partner: ListingPartner{URL: "https://www.booking.com/hotel/x.html"}}, PartnerBrand{"booking", "Booking.com"}},
		{"vrbo", Listing{Partner: ListingPartner{URL: "https://www.vrbo.com/1"}}, PartnerBrand{"vrbo", "Vrbo"}},
		{"expedia", Listing{Partner: ListingPartner{URL: "https://www.expedia.co.uk/h"}}, PartnerBrand{"expedia", "Expedia"}},
		{"other", Listing{Partner: ListingPartner{URL: "https://www.fewo-direkt.de/x"}}, PartnerBrand{"other", "Fewo-direkt"}},
		{"cache url", Listing{Partner: ListingPartner{CacheURL: "https://booking.com/a"}}, PartnerBrand{"booking", "Booking.com"}},
		{"id fallback", Listing{ID: "BC-1"}, PartnerBrand{"booking", "Booking.com"}},
		{"unknown", Listing{ID: "ZZ-1"}, PartnerBrand{}},
	}
	for _, c := range cases {
		if got := c.l.DisplayPartner(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestDisplayPriceGrouping(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{{307.11, "From $307"}, {999.5, "From $1,000"}, {1234567, "From $1,234,567"}}
	for _, c := range cases {
		l := Listing{Property: ListingProperty{Price: c.in}}
		if got := l.DisplayPrice(); got != c.want {
			t.Errorf("%v: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDisplayPriceBreakdown(t *testing.T) {
	cases := []struct {
		name      string
		listing   Listing
		nights    int
		wantNight string
		wantStay  string
	}{
		{
			name:      "nested API price",
			listing:   Listing{Property: ListingProperty{Price: 75785.0}},
			nights:    7,
			wantNight: "$75,785",
			wantStay:  "$530,495",
		},
		{
			name:      "rounded decimal price",
			listing:   Listing{Property: ListingProperty{Price: 307.11}},
			nights:    7,
			wantNight: "$307",
			wantStay:  "$2,150",
		},
		{
			name:      "formatted string fallback",
			listing:   Listing{Property: ListingProperty{Price: "From $120"}},
			nights:    7,
			wantNight: "$120",
			wantStay:  "",
		},
		{
			name:      "invalid stay duration",
			listing:   Listing{Property: ListingProperty{Price: 120.0}},
			nights:    0,
			wantNight: "",
			wantStay:  "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nightly, stay := tc.listing.DisplayPriceBreakdown(tc.nights)
			if nightly != tc.wantNight || stay != tc.wantStay {
				t.Fatalf("DisplayPriceBreakdown() = (%q, %q), want (%q, %q)",
					nightly, stay, tc.wantNight, tc.wantStay)
			}
		})
	}
}

func TestStarsAndScoreEdgeCases(t *testing.T) {
	if got := (Listing{}).DisplayStars(); got != 0 {
		t.Errorf("unrated stars = %d", got)
	}
	if got := (Listing{Property: ListingProperty{StarRating: 9.0}}).DisplayStars(); got != 5 {
		t.Errorf("clamped stars = %d, want 5", got)
	}
	// A string-typed rating must not break decoding or display.
	var p ListingProperty
	if err := json.Unmarshal([]byte(`{"StarRating":"4","ReviewScore":"8.5"}`), &p); err != nil {
		t.Fatal(err)
	}
	l := Listing{Property: p}
	if l.DisplayStars() != 4 {
		t.Errorf("string stars = %d, want 4", l.DisplayStars())
	}
	if s, ok := l.DisplayReviewScore(); !ok || s != 8.5 {
		t.Errorf("string score = %v,%v", s, ok)
	}
}
