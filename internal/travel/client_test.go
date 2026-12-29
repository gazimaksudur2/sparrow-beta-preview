package travel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestColonizeSlug(t *testing.T) {
	if got := ColonizeSlug("canada/ontario"); got != "canada:ontario" {
		t.Fatalf("got %q", got)
	}
	if got := ColonizeSlug("/usa/florida/destin/"); got != "usa:florida:destin" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveLocationAndCategoryNestedItems(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/location", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "ownerdirect.com" {
			t.Fatalf("location missing Origin: %q", r.Header.Get("Origin"))
		}
		if r.Header.Get("X-Api-Key") != "dev-secret-key-123" {
			t.Fatalf("location missing X-Api-Key: %q", r.Header.Get("X-Api-Key"))
		}
		if r.URL.Query().Get("keyword") != "Toronto, ON, Canada" {
			t.Fatalf("unexpected keyword %q", r.URL.Query().Get("keyword"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Keyword": "Toronto, ON, Canada",
			"GeoInfo": map[string]any{
				"LocationSlug":     "canada/ontario/toronto",
				"Slug":             "canada/ontario/toronto",
				"Country":          "Canada",
				"State":            "Ontario",
				"FormattedAddress": "Toronto, ON, Canada",
			},
		})
	})
	mux.HandleFunc("/v1/category/details/canada:ontario:toronto", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "ownerdirect.com" {
			t.Fatalf("category missing Origin")
		}
		if r.Header.Get("X-Api-Key") != "dev-secret-key-123" {
			t.Fatalf("category missing X-Api-Key")
		}
		if r.URL.Query().Get("items") != "true" {
			t.Fatalf("items query must be true, got %q", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Success": true,
			"Result": map[string]any{
				"Count": 72279,
				"Items": []map[string]any{
					{
						"ID": "HA-321564350",
						"GeoInfo": map[string]any{
							"City":    "Flagstaff",
							"Display": "Flagstaff, Arizona, United States",
						},
						"Property": map[string]any{
							"PropertyName": "Downtown Flagstaff Bungalow - 5 minute walk to downtown",
							"PropertySlug": "downtown-flagstaff-bungalow-5-minute-walk-to-downtown",
							"PropertyType": "House",
							"FeatureImage": "downtown-flagstaff-bun-us-flagstaff-ha-321564350-0.jpg",
							"Price":        307.11,
							"CachePrice":   307.11,
							"TopAmenities": []string{"Hot Tub", "Parking", "Balcony/Terrace", "Kitchen"},
							"Counts":       map[string]any{"Reviews": 403},
						},
						"Partner": map[string]any{
							"URL": "https://www.vrbo.com/search?selected=27134753&regionId=1218",
						},
					},
				},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL+"/v1", "ownerdirect.com", "dev-secret-key-123")
	loc, err := c.ResolveLocation(context.Background(), "Toronto, ON, Canada")
	if err != nil {
		t.Fatal(err)
	}
	if loc.Slug != "canada/ontario/toronto" {
		t.Fatalf("slug %q", loc.Slug)
	}
	cat, err := c.CategoryDetails(context.Background(), loc.Slug)
	if err != nil {
		t.Fatal(err)
	}
	listings := cat.Result.Listings()
	if len(listings) != 1 {
		t.Fatalf("listings %#v", listings)
	}
	item := listings[0]
	if item.DisplayTitle() != "Downtown Flagstaff Bungalow - 5 minute walk to downtown" {
		t.Fatalf("title %q", item.DisplayTitle())
	}
	wantImg := "https://imgservice.varoom.com/640x417/downtown-flagstaff-bun-us-flagstaff-ha-321564350-0.jpg"
	if item.DisplayImage() != wantImg {
		t.Fatalf("image %q", item.DisplayImage())
	}
	if !strings.HasPrefix(item.DisplayPrice(), "From $307") {
		t.Fatalf("price %q", item.DisplayPrice())
	}
	if item.DisplayType() != "House" {
		t.Fatalf("type %q", item.DisplayType())
	}
	if item.DisplayLocation() != "Flagstaff, Arizona, United States" {
		t.Fatalf("location %q", item.DisplayLocation())
	}
	if !strings.Contains(item.DisplayURL(), "vrbo.com") {
		t.Fatalf("url %q", item.DisplayURL())
	}
	if len(item.DisplayAmenities()) != 4 {
		t.Fatalf("amenities %#v", item.DisplayAmenities())
	}
}

func TestGetActivities(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/location", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") == "" {
			t.Fatal("expected X-Api-Key on location")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"GeoInfo": map[string]any{"LocationSlug": "usa/florida/destin"},
		})
	})
	mux.HandleFunc("/v1/category/details/usa:florida:destin", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("items") != "true" {
			t.Fatalf("items=%q", r.URL.Query().Get("items"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Success": true, "Result": map[string]any{"Count": 0}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL+"/v1", "ownerdirect.com", "dev-secret-key-123")
	cat, err := c.GetActivities(context.Background(), "destin")
	if err != nil {
		t.Fatal(err)
	}
	if cat.Result.Count != 0 {
		t.Fatalf("count %d", cat.Result.Count)
	}
}

func TestSetCategoryBaseURLUsedByGetActivities(t *testing.T) {
	locationCalls := 0
	categoryCalls := 0

	location := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		locationCalls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"GeoInfo": map[string]any{"LocationID": "1819"},
			"Slug":    "canada/ontario/toronto",
		})
	}))
	defer location.Close()

	category := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		categoryCalls++
		if r.URL.Path != "/v1/category/details/canada:ontario:toronto:1819" {
			t.Errorf("unexpected category path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Success": true})
	}))
	defer category.Close()

	client := NewClient(location.URL+"/v1", "ownerdirect.com", "test-key")
	client.SetCategoryBaseURL(category.URL + "/v1")
	if _, err := client.GetActivities(context.Background(), "Toronto"); err != nil {
		t.Fatal(err)
	}
	if locationCalls != 1 {
		t.Fatalf("location calls = %d, want 1", locationCalls)
	}
	if categoryCalls != 1 {
		t.Fatalf("category calls = %d, want 1", categoryCalls)
	}
}

func TestCategoryBaseSplit(t *testing.T) {
	upstreamCategoryCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/location":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"GeoInfo": map[string]any{
					"LocationSlug": "canada/ontario/toronto",
					"LocationID":   "1819",
				},
			})
		case "/v1/category/details/canada:ontario:toronto":
			upstreamCategoryCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Success": true,
				"Result":  map[string]any{"Count": 1},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/category/details/canada:ontario:toronto:1819" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Success": true,
			"Result":  map[string]any{"Count": 1, "Items": []any{}},
		})
	}))
	defer local.Close()

	c := NewClient(upstream.URL+"/v1", "ownerdirect.com", "dev-secret-key-123")
	c.SetCategoryBaseURL(local.URL + "/v1")

	if _, err := c.GetActivities(context.Background(), "Toronto"); err != nil {
		t.Fatal(err)
	}
	if upstreamCategoryCalls != 0 {
		t.Fatalf("category call unexpectedly used upstream base %d times", upstreamCategoryCalls)
	}

	c.SetCategoryBaseURL("")
	if _, err := c.GetActivities(context.Background(), "Toronto"); err != nil {
		t.Fatal(err)
	}
	if upstreamCategoryCalls != 1 {
		t.Fatalf("category fallback expected one upstream call, got %d", upstreamCategoryCalls)
	}
}

func TestCategoryDetailsJSONPreservesUpstreamResponse(t *testing.T) {
	const response = `{"Success":true,"Extra":{"kept":true},"Result":{"Count":7}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/category/details/canada:ontario:toronto:1819" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("items"); got != "false" {
			t.Errorf("items query = %q", got)
		}
		if got := r.URL.Query().Get("cursor"); got != "24" {
			t.Errorf("cursor query = %q", got)
		}
		if r.Header.Get("Origin") != "ownerdirect.com" ||
			r.Header.Get("X-Api-Key") != "test-key" {
			t.Errorf("missing upstream auth headers: %#v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer srv.Close()

	client := NewClient(srv.URL+"/v1", "ownerdirect.com", "test-key")
	raw, err := client.CategoryDetailsJSON(context.Background(),
		"canada:ontario:toronto:1819",
		url.Values{"items": {"false"}, "cursor": {"24"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != response {
		t.Fatalf("response was reshaped: %s", raw)
	}
}

func TestGetListingsForwardsFiltersAndStringCursor(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/travel/location", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("keyword"); got != "San Francisco" {
			t.Fatalf("location keyword = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Slug":    "usa/california/san-francisco",
			"GeoInfo": map[string]any{"LocationID": "178305"},
		})
	})
	mux.HandleFunc("/category/v1/category/details/usa:california:san-francisco:178305", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		for key, want := range map[string]string{
			"items":         "1",
			"limit":         "20",
			"guests":        "2",
			"amenities":     "10,15",
			"property_type": "1-7",
			"cursor":        "CAT-DEMO-NEXT-2",
		} {
			if got := query.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Result": map[string]any{
				"Count":         41,
				"AverageRating": 8.23,
				"UpdatedAt":     "2026-12-22T06:31:18Z",
				"NextCursor":    "CAT-DEMO-NEXT-3",
				"Items": []map[string]any{{
					"ID": "CAT-DEMO-WHARF-0001",
					"Property": map[string]any{
						"PropertyTypeID": 1,
						"PropertyType":   "Hotel",
						"Price":          205,
						"TopListedAmenities": []map[string]string{
							{"ID": "7", "Name": "Internet"},
						},
						"PetFriendly": true,
					},
					"Partner": map[string]any{
						"Name": "Booking.com",
						"URL":  "https://www.booking.com/hotel/example",
					},
				}},
			},
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL+"/travel", "sparrow.example", "test-key")
	client.SetCategoryBaseURL(server.URL + "/category/v1")
	query := url.Values{
		"limit":         {"20"},
		"guests":        {"2"},
		"amenities":     {"10,15"},
		"property_type": {"1-7"},
		"cursor":        {"CAT-DEMO-NEXT-2"},
	}
	response, err := client.GetListings(context.Background(), "San Francisco", query)
	if err != nil {
		t.Fatal(err)
	}
	if response.Result.Count != 41 || response.Result.NextCursor != "CAT-DEMO-NEXT-3" ||
		response.Result.UpdatedAt != "2026-12-22T06:31:18Z" {
		t.Fatalf("result metadata = %#v", response.Result)
	}
	listings := response.Result.Listings()
	if len(listings) != 1 || listings[0].Property.PropertyTypeID != 1 {
		t.Fatalf("listings = %#v", listings)
	}
	if got := listings[0].DisplayAmenities(); len(got) != 1 || got[0] != "Internet" {
		t.Fatalf("amenities = %#v", got)
	}
}

func TestGetListingsBySlugSkipsLocationResolutionAndUsesLocationID(t *testing.T) {
	categoryRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/category/v1/category/details/turkey:istanbul:901" {
			t.Errorf("category path = %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		categoryRequests++
		if r.URL.Query().Get("items") != "1" || r.URL.Query().Get("limit") != "9" {
			t.Errorf("category query = %v", r.URL.Query())
		}
		if r.Header.Get("X-Api-Key") != "test-key" {
			t.Errorf("X-Api-Key = %q", r.Header.Get("X-Api-Key"))
		}
		_, _ = w.Write([]byte(`{"Result":{"Count":1,"Items":[]}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL+"/travel", "sparrow.example", "test-key")
	client.SetCategoryBaseURL(server.URL + "/category/v1")
	result, err := client.GetListingsBySlug(
		context.Background(),
		"turkey/istanbul",
		"901",
		url.Values{"limit": {"9"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Result.Count != 1 || categoryRequests != 1 {
		t.Fatalf("result=%#v category requests=%d", result.Result, categoryRequests)
	}
}

func TestValidLocationSlug(t *testing.T) {
	for _, slug := range []string{"turkey/istanbul/sultanahmet", "usa", "usa/california/san-francisco"} {
		if !ValidLocationSlug(slug) {
			t.Errorf("ValidLocationSlug(%q) = false", slug)
		}
	}
	for _, slug := range []string{"", "/turkey/istanbul", "turkey//istanbul", "turkey/../istanbul", "turkey:istanbul", "turkey?items=1"} {
		if ValidLocationSlug(slug) {
			t.Errorf("ValidLocationSlug(%q) = true", slug)
		}
	}
}

func TestListingDetailsUsesCategoryAPIBase(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/category/v1/listing/details/CAT-DEMO-WHARF-0001", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "test-key" {
			t.Errorf("X-Api-Key = %q", r.Header.Get("X-Api-Key"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ID": "CAT-DEMO-WHARF-0001",
			"Property": map[string]any{
				"PropertyName":     "Demo Fishermans Wharf Hotel",
				"PropertySlug":     "demo-fishermans-wharf-hotel",
				"PropertyTypeID":   1,
				"PropertyType":     "Hotel",
				"LicenseNumber":    "DEMO-LIC-020020",
				"IsNew":            false,
				"Subtitle":         "2 Bedroom Hotel in Fisherman's Wharf, San Francisco",
				"ShortDescription": "A welcoming hotel by the waterfront.",
				"Description":      "Partner description.",
				"RoomType":         "Hotel room",
				"RoomSize":         440,
				"Price":            205,
				"Beds":             []map[string]any{{"BedType": "Queen", "Quantity": 1}},
				"AmenityGroups":    []map[string]any{{"Category": "Internet", "Items": []map[string]any{{"ID": "7", "Name": "Internet"}}}},
				"Facilities":       []map[string]any{{"Category": "Bathroom", "Items": []string{"Shower"}}},
				"Policies":         []map[string]any{{"PolicyType": "Pets", "Title": "Pet policy", "Details": "Pets are not allowed.", "Allowed": false}},
			},
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL+"/travel", "sparrow.example", "test-key")
	client.SetCategoryBaseURL(server.URL + "/category/v1")
	listing, err := client.ListingDetails(context.Background(), "CAT-DEMO-WHARF-0001")
	if err != nil {
		t.Fatal(err)
	}
	if listing.DisplayTitle() != "Demo Fishermans Wharf Hotel" || listing.Property.Price != float64(205) {
		t.Fatalf("listing = %#v", listing)
	}
	property := listing.Property
	if property.PropertySlug != "demo-fishermans-wharf-hotel" ||
		property.LicenseNumber != "DEMO-LIC-020020" ||
		property.Subtitle != "2 Bedroom Hotel in Fisherman's Wharf, San Francisco" ||
		property.ShortDescription != "A welcoming hotel by the waterfront." ||
		property.Description != "Partner description." || property.RoomType != "Hotel room" ||
		property.RoomSize != 440 || len(property.Beds) != 1 || property.Beds[0].BedType != "Queen" ||
		len(property.AmenityGroups) != 1 || property.AmenityGroups[0].Items[0].Name != "Internet" ||
		len(property.Facilities) != 1 || property.Facilities[0].Items[0] != "Shower" ||
		len(property.Policies) != 1 || property.Policies[0].Allowed == nil || *property.Policies[0].Allowed {
		t.Fatalf("decoded API property fields = %#v", property)
	}
}

func TestFlatListingFallback(t *testing.T) {
	item := Listing{
		ID:        "p1",
		Title:     "Lake House",
		Image:     "https://example.com/a.jpg",
		PriceFrom: 120,
	}
	if item.DisplayTitle() != "Lake House" {
		t.Fatal(item.DisplayTitle())
	}
	if item.DisplayImage() != "https://example.com/a.jpg" {
		t.Fatal(item.DisplayImage())
	}
}

func TestPropertyImageURL(t *testing.T) {
	base := "https://imgservice.varoom.com"
	cases := []struct {
		feature string
		want    string
	}{
		{"", ""},
		{"  ", ""},
		{"downtown-flagstaff-bun-us-flagstaff-ha-321564350-0.jpg", base + "/640x417/downtown-flagstaff-bun-us-flagstaff-ha-321564350-0.jpg"},
		{"Downtown.JPG", base + "/640x417/Downtown.JPG"},
		{"AzRT8xsWDLcIb870djrKFRX11IQf69xPiyIzIO_JKLa4SGWLX6PJCZdsWfg0KxD3", base + "/jpg/AzRT8xsWDLcIb870djrKFRX11IQf69xPiyIzIO_JKLa4SGWLX6PJCZdsWfg0KxD3"},
	}
	for _, tc := range cases {
		if got := PropertyImageURL(base+"/", tc.feature); got != tc.want {
			t.Fatalf("PropertyImageURL(%q)=%q want %q", tc.feature, got, tc.want)
		}
	}
}
