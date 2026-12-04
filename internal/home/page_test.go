package home

import (
	"strings"
	"testing"

	"sparrowPresto/internal/travel"
)

func TestInjectCards(t *testing.T) {
	body := `
<div class="pres__tiles-container" id="id2lqh">
  <div id="wrap">
    <div class="tiles-wrapper">
      <div class="tiles-item">
        <div class="pres__row-container"><div class="old-card">OLD</div></div>
      </div>
    </div>
  </div>
</div>`
	out, ok := injectCards(body, "id2lqh", `<div class="new-card">NEW</div>`)
	if !ok {
		t.Fatal("expected inject ok")
	}
	if strings.Contains(out, "OLD") {
		t.Fatalf("old content remains: %s", out)
	}
	if !strings.Contains(out, `<div class="pres__row-container"><div class="new-card">NEW</div></div>`) {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRenderCardsIncludesTitle(t *testing.T) {
	html := renderCards([]travel.Listing{{
		ID: "HA-1",
		Property: travel.ListingProperty{
			PropertyName: "Downtown Flagstaff Bungalow",
			FeatureImage: "downtown-flagstaff-bun-us-flagstaff-ha-321564350-0.jpg",
			Price:        307.11,
			PropertyType: "House",
			TopAmenities: []string{"Hot Tub", "Parking"},
		},
		Partner: travel.ListingPartner{URL: "https://www.vrbo.com/example"},
		GeoInfo: travel.ListingGeoInfo{Display: "Flagstaff, Arizona, United States"},
	}})
	if !strings.Contains(html, "Downtown Flagstaff Bungalow") {
		t.Fatalf("missing title: %s", html)
	}
	if !strings.Contains(html, "property-tiles sp-property-card") {
		t.Fatalf("missing card class")
	}
	if !strings.Contains(html, "imgservice.varoom.com/640x417/") {
		t.Fatalf("missing image service URL: %s", html)
	}
	if !strings.Contains(html, "From $307") {
		t.Fatalf("missing price: %s", html)
	}
	if !strings.Contains(html, "Hot Tub") {
		t.Fatalf("missing amenity: %s", html)
	}
}

func TestBuildPageJSONOverridesBody(t *testing.T) {
	cdn := []byte(`{"head":{"title":"Home"},"body":{"content":"OLD"},"tiles_component":[]}`)
	out, err := BuildPageJSON(cdn, "STATIC")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"content":"STATIC"`) {
		t.Fatalf("body not overridden: %s", out)
	}
	if !strings.Contains(string(out), `"title":"Home"`) {
		t.Fatalf("head lost: %s", out)
	}
}
