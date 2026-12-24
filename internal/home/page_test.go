package home

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sparrowPresto/internal/travel"
)

func renderTestCards(t *testing.T, listings []travel.Listing) string {
	t.Helper()
	tilesTemplate, err := loadTilesTemplate()
	if err != nil {
		t.Fatal(err)
	}
	out, err := renderCards(tilesTemplate, TilesComponent{
		Keyword:            "Flagstaff, Arizona",
		TilesBlockID:       "block-test",
		TilesComponentType: "property",
	}, listings)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInjectCards(t *testing.T) {
	body := `
<div class="pres__tiles-container" id="id2lqh">
  <div id="wrap">
    <div class="tiles-wrapper">
      <div class="tiles-item">
        <div class="pres__row-container pres__row-container--v3" data-layout="grid"><div class="old-card">OLD</div></div>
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
	if !strings.Contains(out, `<div class="pres__row-container pres__row-container--v3" data-layout="grid"><div class="new-card">NEW</div></div>`) {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestClearPropertyTilesRemovesUpstreamContentAndKeepsPlaceholders(t *testing.T) {
	body := `<section><div class="pres__tiles-container" id="block-test"><div class="pres__row-container pres__row-container--v3"><div class="old-card">UPSTREAM TILE 1</div></div><div class="pres__row-container pres__row-container--v3"><div class="old-card">UPSTREAM TILE 2</div></div></div><p>Keep this</p></section>`
	out, components := clearPropertyTiles(body, []TilesComponent{
		{TilesBlockID: "block-test", TilesComponentType: "property"},
		{TilesBlockID: "other", TilesComponentType: "editorial"},
	})
	if len(components) != 1 || components[0].TilesBlockID != "block-test" {
		t.Fatalf("property components = %#v, want only block-test", components)
	}
	if strings.Contains(out, "UPSTREAM TILE 1") || strings.Contains(out, "UPSTREAM TILE 2") {
		t.Fatalf("upstream tile content remains: %s", out)
	}
	if strings.Count(out, `<div class="pres__row-container pres__row-container--v3"></div>`) != 2 {
		t.Fatalf("expected both empty row placeholders to remain: %s", out)
	}
	if !strings.Contains(out, `<p>Keep this</p>`) {
		t.Fatalf("surrounding upstream content was removed: %s", out)
	}
}

func TestClearPropertyTilesFromHomeResponse(t *testing.T) {
	root, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "api", "home.json"))
	if os.IsNotExist(err) {
		t.Skip("api/home.json is an optional local CDN fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	page, err := ParseCDN(raw)
	if err != nil {
		t.Fatal(err)
	}

	body, components := clearPropertyTiles(page.Body.Content, page.TilesComponent)
	if len(components) == 0 {
		t.Fatal("home response has no property tiles components")
	}
	if strings.Contains(body, "js-property-tile") {
		t.Fatal("upstream property tile markup remains")
	}
	for _, component := range components {
		blockStart := strings.Index(body, `id="`+component.TilesBlockID+`"`)
		if blockStart < 0 {
			t.Errorf("property block %q missing", component.TilesBlockID)
			continue
		}
		blockStart, blockEnd, ok := findBlockBounds(body, component.TilesBlockID)
		if !ok {
			t.Errorf("tile block %q bounds could not be found", component.TilesBlockID)
			continue
		}
		_, innerStart, ok := findRowContainer(body, blockStart, blockEnd)
		if !ok || !strings.HasPrefix(body[innerStart:], `</div>`) {
			t.Errorf("empty row placeholder missing for block %q", component.TilesBlockID)
		}
	}
}

func TestHydrateBodyKeepsUpstreamTilesWhenTravelAPIHasNoListings(t *testing.T) {
	body := `<div class="pres__tiles-container" id="block-test"><div class="pres__row-container pres__row-container--v3"><div class="old-card">UPSTREAM TILE</div></div></div>`
	component := TilesComponent{
		Keyword:            "Turkey",
		TilesBlockID:       "block-test",
		TilesPerPage:       4,
		TilesComponentType: "property",
	}

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "API error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
			},
		},
		{
			name: "empty listings",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/location" {
					_, _ = w.Write([]byte(`{"Slug":"turkey"}`))
					return
				}
				_, _ = w.Write([]byte(`{"Result":{"Count":0}}`))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()

			client := travel.NewClient(server.URL, "", "")
			got, err := HydrateBody(context.Background(), body, []TilesComponent{component}, client)
			if err != nil {
				t.Fatal(err)
			}
			if got != body {
				t.Fatalf("upstream tiles changed without replacement listings:\n%s", got)
			}
		})
	}
}

func TestHydrateBodyFiltersByPropertyTypeAndLinksTileToLocalDetails(t *testing.T) {
	body := `<div class="pres__tiles-container" id="block-test"><div class="pres__row-container pres__row-container--v3"></div></div>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/location" {
			_, _ = w.Write([]byte(`{"Slug":"turkey"}`))
			return
		}
		if got := r.URL.Query().Get("property_type"); got != "5" {
			t.Errorf("property_type = %q, want 5", got)
		}
		if got := r.URL.Query().Get("limit"); got != "4" {
			t.Errorf("limit = %q, want 4", got)
		}
		_, _ = w.Write([]byte(`{"Result":{"Count":1,"Items":[{"ID":"BC-42","Property":{"PropertyName":"Turkey Resort","Price":100},"Partner":{"Name":"Booking.com","URL":"https://partner.example/stay"}}]}}`))
	}))
	defer server.Close()

	got, err := HydrateBody(context.Background(), body, []TilesComponent{{
		Keyword:            "Turkey",
		PropertyTypeID:     "5",
		TilesBlockID:       "block-test",
		TilesPerPage:       4,
		TilesComponentType: "property",
	}}, travel.NewClient(server.URL, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-detail-url="/property/BC-42?destination=Turkey"`,
		`href="/property/BC-42?destination=Turkey"`,
		`href="https://partner.example/stay" rel="nofollow" target="_blank">View Deal</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hydrated home tile missing %q:\n%s", want, got)
		}
	}
	if strings.Count(got, `href="https://partner.example/stay"`) != 1 {
		t.Errorf("partner link should appear only on View Deal: %s", got)
	}
}

func TestRenderCardsIncludesTitle(t *testing.T) {
	html := renderTestCards(t, []travel.Listing{{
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
	if !strings.Contains(html, `src="/images/1.jpg"`) {
		t.Fatalf("missing local listing image: %s", html)
	}
	if strings.Contains(html, "imgservice.varoom.com") {
		t.Fatalf("API feature image was rendered: %s", html)
	}
	for _, want := range []string{
		`<span class="tile-price-value">$307</span>`,
		`<span class="tile-price-unit">/night</span>`,
		`7 nights - $2,150`,
		`src="/static/img/info.svg"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing price markup %q: %s", want, html)
		}
	}
	if !strings.Contains(html, "Hot Tub") {
		t.Fatalf("missing amenity: %s", html)
	}
	if !strings.Contains(html, `data-tiles-block-id="block-test" data-location="Flagstaff, Arizona"`) {
		t.Fatalf("component metadata missing from template output: %s", html)
	}
}

func TestRenderCardsUsesLocalImageRotation(t *testing.T) {
	listings := make([]travel.Listing, 5)
	for i := range listings {
		listings[i] = fullListing()
		listings[i].ID = "BC-" + strconv.Itoa(i)
		listings[i].Property.FeatureImage = "dummy-api-image.jpg"
	}

	out := renderTestCards(t, listings)
	for _, want := range []string{
		`src="/images/1.jpg"`,
		`src="/images/2.jpg"`,
		`src="/images/3.jpg"`,
		`src="/images/4.jpg"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing local image %s in rendered cards", want)
		}
	}
	if got := strings.Count(out, `src="/images/1.jpg"`); got != 2 {
		t.Errorf("first local image occurrences = %d, want 2", got)
	}
	if strings.Contains(out, "imgservice.varoom.com") {
		t.Fatal("API feature image was rendered")
	}
}

func TestRenderCardsCanLinkToLocalPropertyDetails(t *testing.T) {
	tilesTemplate, err := loadTilesTemplate()
	if err != nil {
		t.Fatal(err)
	}
	out, err := renderCards(tilesTemplate, TilesComponent{
		Keyword:       "San Francisco",
		TilesBlockID:  "listing-results",
		LinkToDetails: true,
	}, []travel.Listing{fullListing()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `href="/property/BC-9967917?destination=San`) {
		t.Fatalf("property card does not link to local details: %s", out)
	}
	if !strings.Contains(out, `href="https://www.booking.com/hotel/us/shoreline-towers-2086-destin.html" rel="nofollow" target="_blank">View Deal</a>`) {
		t.Fatalf("partner deal link was not preserved: %s", out)
	}
	if strings.Count(out, `href="https://www.booking.com/hotel/us/shoreline-towers-2086-destin.html"`) != 1 {
		t.Fatalf("partner URL should only be used by View Deal: %s", out)
	}
}

func TestRenderCardsReferencesStaticSVGAssets(t *testing.T) {
	root, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	out := renderTestCards(t, []travel.Listing{fullListing()})
	assets := []string{
		"heart-outline.svg",
		"heartSVG.svg",
		"info.svg",
		"location-marker-icon-2.svg",
		"more.svg",
		"award.svg",
		"nextArrowSVG.svg",
		"parking.svg",
		"pool.svg",
		"starSVG.svg",
		"thumbSVG.svg",
	}
	for _, asset := range assets {
		path := filepath.Join(root, "static", "img", asset)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("static icon %q is unavailable: %v", asset, err)
		}
	}
	for src, want := range map[string]int{
		`src="/static/img/heart-outline.svg"`:          1,
		`src="/static/img/location-marker-icon-2.svg"`: 1,
		`src="/static/img/nextArrowSVG.svg"`:           2,
		`src="/static/img/pool.svg"`:                   0,
		`src="/static/img/starSVG.svg"`:                3,
		`src="/static/img/thumbSVG.svg"`:               1,
	} {
		if got := strings.Count(out, src); got != want {
			t.Errorf("%s occurrences = %d, want %d", src, got, want)
		}
	}
	if strings.Contains(out, "<svg") {
		t.Error("rendered card contains inline SVG instead of static icon references")
	}
}

func TestBuildPageJSONOverridesBody(t *testing.T) {
	cdn := []byte(`{"head":{"title":"Home"},"body":{"content":"OLD"},"tiles_component":[{"tiles_block_id":"block-test","keyword":"Flagstaff","pt":"5"}]}`)
	page, err := ParseCDN(cdn)
	if err != nil {
		t.Fatal(err)
	}
	if got := page.TilesComponent[0].PropertyTypeID; got != "5" {
		t.Fatalf("property type ID = %q, want 5", got)
	}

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
	if !strings.Contains(string(out), `"tiles_block_id":"block-test"`) || !strings.Contains(string(out), `"keyword":"Flagstaff"`) {
		t.Fatalf("tiles component metadata lost: %s", out)
	}
	if !strings.Contains(string(out), `"pt":"5"`) {
		t.Fatalf("property type ID lost: %s", out)
	}
}

func fullListing() travel.Listing {
	return travel.Listing{
		ID: "BC-9967917",
		Property: travel.ListingProperty{
			PropertyName: "Shoreline Towers 2086",
			FeatureImage: "shoreline-towers-2086-us-destin-bc-9967917-0.jpg",
			Price:        1353.88,
			PropertyType: "House",
			ReviewScore:  10,
			StarRating:   3,
			TopAmenities: []string{"Private Beach", "Oceanfront", "Pool"},
			Counts:       travel.ListingCounts{Bedroom: 6, Bathroom: 6, Reviews: 9, Occupancy: 15},
		},
		Partner: travel.ListingPartner{URL: "https://www.booking.com/hotel/us/shoreline-towers-2086-destin.html"},
		GeoInfo: travel.ListingGeoInfo{
			City: "Destin",
			Categories: []travel.GeoCategory{
				{Name: "USA", Type: "country"},
				{Name: "Florida", Type: "state"},
				{Name: "Fort Walton Beach - Destin", Type: "region"},
				{Name: "Holiday Isle", Type: "neighborhood"},
			},
		},
	}
}

func TestRenderCardsReferenceLayout(t *testing.T) {
	out := renderTestCards(t, []travel.Listing{fullListing()})

	if n := strings.Count(out, `class="pres__star"`); n != 3 {
		t.Errorf("stars = %d, want 3", n)
	}
	for _, want := range []string{
		`>10.0</span>`,
		`(9 Reviews)`,
		`>House</span>`,
		`6 Bedrooms`,
		`6 Baths`,
		`15 Guests`,
		`<span class="tile-price-value">$1,354</span>`,
		`7 nights - $9,477`,
		`>View Deal</a>`,
		`partner-logo partner-logo--booking`,
		`src="/images/booking.webp"`,
		`href="https://www.booking.com/hotel/us/shoreline-towers-2086-destin.html" rel="nofollow" target="_blank"`,
		`class="tiles-btn fav-icon" data-id="BC-9967917"`,
		`aria-pressed="false"`,
		`data-wishlist-heart`,
		`class="slide-arrow slide-prev"`,
		`class="slide-arrow slider-next"`,
		`data-slide-index="4"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "View Availability") {
		t.Error("old CTA text still present")
	}

	// Reference order: stars/type, title, location, review score, attributes, amenities, footer.
	order := []string{"pres__stars", "property-title", "property-breadcrumb", "pres__rating-review", "property-attributes", "pres__amenities", "tile-footer"}
	prev := -1
	for _, marker := range order {
		idx := strings.Index(out, marker)
		if idx < 0 || idx < prev {
			t.Fatalf("%q out of order (idx %d, prev %d)", marker, idx, prev)
		}
		prev = idx
	}

	// Breadcrumb: parent first, neighborhood last, country/region omitted.
	if !(strings.Index(out, ">Destin<") < strings.Index(out, ">Holiday Isle<")) {
		t.Error("breadcrumb order wrong")
	}
	if strings.Contains(out, "Fort Walton") || strings.Contains(out, ">USA<") {
		t.Error("region/country leaked into breadcrumb")
	}
	if strings.Count(out, "<div") != strings.Count(out, "</div>") {
		t.Errorf("unbalanced divs: %d open, %d close", strings.Count(out, "<div"), strings.Count(out, "</div>"))
	}
}

func TestRenderCardsNewWithoutReviews(t *testing.T) {
	l := fullListing()
	l.Property.ReviewScore = 0
	l.Property.Counts.Reviews = 0
	l.Property.StarRating = nil
	out := renderTestCards(t, []travel.Listing{l})

	if !strings.Contains(out, `>New</span>`) || !strings.Contains(out, "no-review") {
		t.Errorf("expected New badge: %s", out)
	}
	if strings.Contains(out, "pres__stars") || strings.Contains(out, "pres__divider") {
		t.Error("star row/divider should be omitted for unrated listings")
	}
	if strings.Contains(out, "number-of-review") {
		t.Error("review count should be omitted")
	}
}

func TestRenderCardsLimitsLongTitlesAndAmenities(t *testing.T) {
	listing := fullListing()
	listing.Property.PropertyName = "A Beautiful Seaside Home With An Extraordinarily Long Property Name"
	listing.Property.TopAmenities = []string{
		"Private Beach With A Very Long Scenic Shoreline",
		"Oceanfront",
		"Pool",
		"Extremely Spacious Outdoor Entertainment Area",
	}
	out := renderTestCards(t, []travel.Listing{listing})

	title := listing.Property.PropertyName
	if !strings.Contains(out, `title="`+title+`">`+truncateTileText(title, 55)+`</a>`) {
		t.Error("expected full title attribute and truncated title text")
	}
	amenitiesStart := strings.Index(out, `class="ellipsis color-dark pres__amenities"`)
	if amenitiesStart < 0 {
		t.Fatal("missing amenities list")
	}
	amenitiesEnd := strings.Index(out[amenitiesStart:], "</ul>")
	if amenitiesEnd < 0 {
		t.Fatal("amenities list is not closed")
	}
	amenitiesHTML := out[amenitiesStart : amenitiesStart+amenitiesEnd]
	if count := strings.Count(amenitiesHTML, "<li"); count != 3 {
		t.Errorf("amenity list item count = %d, want 2 amenities and overflow indicator", count)
	}
	if !strings.Contains(amenitiesHTML, `title="Private Beach With A Very Long Scenic Shoreline">`+truncateTileText(listing.Property.TopAmenities[0], 22)) {
		t.Error("expected full amenity title and truncated display text")
	}
	if !strings.Contains(amenitiesHTML, `class="amenity-more" title="More amenities available"`) {
		t.Error("missing amenities overflow indicator")
	}
	for _, omitted := range listing.Property.TopAmenities[2:] {
		if strings.Contains(amenitiesHTML, omitted) {
			t.Errorf("amenity beyond the first two was rendered: %q", omitted)
		}
	}
}

func TestRenderCardsSingularReview(t *testing.T) {
	l := fullListing()
	l.Property.Counts.Reviews = 1
	if out := renderTestCards(t, []travel.Listing{l}); !strings.Contains(out, "(1 Review)") {
		t.Errorf("want singular label: %s", out)
	}
}

func TestRenderCardsSingularAttributes(t *testing.T) {
	l := fullListing()
	l.Property.Counts = travel.ListingCounts{Bedroom: 1, Bathroom: 1, Occupancy: 1}
	out := renderTestCards(t, []travel.Listing{l})
	for _, want := range []string{"1 Bedroom", "1 Bath", "1 Guest"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in: %s", want, out)
		}
	}
}

func TestRenderCardsPartnerVariants(t *testing.T) {
	l := fullListing()
	l.Partner.URL = "https://www.vrbo.com/1"
	if out := renderTestCards(t, []travel.Listing{l}); !strings.Contains(out, "partner-logo--vrbo") {
		t.Errorf("vrbo wordmark missing: %s", out)
	}

	// Unknown partner: no logo, CTA still rendered.
	l.ID = "ZZ-1"
	l.Partner = travel.ListingPartner{}
	out := renderTestCards(t, []travel.Listing{l})
	if strings.Contains(out, "partner-logo") {
		t.Errorf("unexpected wordmark: %s", out)
	}
	if !strings.Contains(out, "View Deal") {
		t.Errorf("empty partner column / CTA missing: %s", out)
	}
}

func TestRenderCardsEscapesTitle(t *testing.T) {
	l := fullListing()
	l.Property.PropertyName = `<script>alert(1)</script> "Villa"`
	out := renderTestCards(t, []travel.Listing{l})
	if strings.Contains(out, "<script>") {
		t.Fatalf("title not escaped: %s", out)
	}
}

func TestRenderCardsRejectsUnsafeURLScheme(t *testing.T) {
	l := fullListing()
	l.Partner.URL = "javascript:alert(1)"
	out := renderTestCards(t, []travel.Listing{l})
	if strings.Contains(out, `href="javascript:`) {
		t.Fatalf("unsafe URL scheme was rendered: %s", out)
	}
}

// The new card markup must survive the real injector's div-depth scan and
// leave the surrounding template intact.
func TestInjectRendersNewCards(t *testing.T) {
	body := `<div class="pres__tiles-container" id="blk"><div class="tiles-wrapper"><div class="pres__row-container pres__row-container--v3"><div class="old">OLD</div></div></div></div><p id="after">AFTER</p>`
	cards := renderTestCards(t, []travel.Listing{fullListing(), fullListing()})
	out, ok := injectCards(body, "blk", cards)
	if !ok {
		t.Fatal("inject failed")
	}
	if strings.Contains(out, "OLD") {
		t.Error("placeholder not replaced")
	}
	if strings.Count(out, "js-property-tile") != 2 {
		t.Errorf("want 2 cards, out: %s", out)
	}
	if !strings.HasSuffix(out, `</div></div></div><p id="after">AFTER</p>`) {
		t.Errorf("surrounding markup damaged: %s", out[len(out)-120:])
	}
}
