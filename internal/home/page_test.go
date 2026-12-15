package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sparrowPresto/internal/travel"
)

func renderTestCards(t *testing.T, listings []travel.Listing) string {
	t.Helper()
	icons, err := loadIconAssets()
	if err != nil {
		t.Fatal(err)
	}
	tilesTemplate, err := loadTilesTemplate()
	if err != nil {
		t.Fatal(err)
	}
	out, err := renderCards(tilesTemplate, TilesComponent{
		Keyword:            "Flagstaff, Arizona",
		TilesBlockID:       "block-test",
		TilesComponentType: "property",
	}, listings, icons)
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

func TestClearPropertyTilesRemovesUpstreamContentAndKeepsPlaceholder(t *testing.T) {
	body := `<section><div class="pres__tiles-container" id="block-test"><div class="pres__row-container"><div class="old-card">UPSTREAM TILE</div></div></div><p>Keep this</p></section>`
	out, components := clearPropertyTiles(body, []TilesComponent{
		{TilesBlockID: "block-test", TilesComponentType: "property"},
		{TilesBlockID: "other", TilesComponentType: "editorial"},
	})
	if len(components) != 1 || components[0].TilesBlockID != "block-test" {
		t.Fatalf("property components = %#v, want only block-test", components)
	}
	if strings.Contains(out, "UPSTREAM TILE") {
		t.Fatalf("upstream tile content remains: %s", out)
	}
	if !strings.Contains(out, `<div class="pres__row-container"></div>`) {
		t.Fatalf("empty row placeholder missing: %s", out)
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
		if blockStart < 0 || !strings.Contains(body[blockStart:], `<div class="pres__row-container"></div>`) {
			t.Errorf("empty row placeholder missing for block %q", component.TilesBlockID)
		}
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
	if !strings.Contains(html, "imgservice.varoom.com/640x417/") {
		t.Fatalf("missing image service URL: %s", html)
	}
	if !strings.Contains(html, "From $307") {
		t.Fatalf("missing price: %s", html)
	}
	if !strings.Contains(html, "Hot Tub") {
		t.Fatalf("missing amenity: %s", html)
	}
	if !strings.Contains(html, `data-tiles-block-id="block-test" data-location="Flagstaff, Arizona"`) {
		t.Fatalf("component metadata missing from template output: %s", html)
	}
}

func TestRenderCardsUsesStaticSVGAssets(t *testing.T) {
	icons, err := loadIconAssets()
	if err != nil {
		t.Fatal(err)
	}

	out := renderTestCards(t, []travel.Listing{fullListing()})
	for _, icon := range []string{icons.heart, icons.star, icons.thumb} {
		if !strings.Contains(out, icon) {
			t.Errorf("rendered card is missing static SVG asset %q", icon)
		}
	}
	if count := strings.Count(out, icons.nextArrow); count != 2 {
		t.Errorf("next arrow occurrences = %d, want 2", count)
	}
}

func TestBuildPageJSONOverridesBody(t *testing.T) {
	cdn := []byte(`{"head":{"title":"Home"},"body":{"content":"OLD"},"tiles_component":[{"tiles_block_id":"block-test","keyword":"Flagstaff"}]}`)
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
			Counts:       travel.ListingCounts{Reviews: 9},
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
		`pres__divider`,
		`>10.0</span>`,
		`(9 Reviews)`,
		`>House</span>`,
		`From $1,354`,
		`> Check Dates </a>`,
		`partner-logo partner-logo--booking`,
		`Booking<span class="partner-logo__tld">.com</span>`,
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

	// Reference order inside the details block: rating row, title, amenities, location, footer.
	order := []string{"pres__rating-review", "property-title", "pres__amenities", "property-breadcrumb", "cta-btn-all"}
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

func TestRenderCardsSingularReview(t *testing.T) {
	l := fullListing()
	l.Property.Counts.Reviews = 1
	if out := renderTestCards(t, []travel.Listing{l}); !strings.Contains(out, "(1 Review)") {
		t.Errorf("want singular label: %s", out)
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
	if !strings.Contains(out, `<div class="pres-column"></div>`) || !strings.Contains(out, "Check Dates") {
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
	body := `<div class="pres__tiles-container" id="blk"><div class="tiles-wrapper"><div class="pres__row-container"><div class="old">OLD</div></div></div></div><p id="after">AFTER</p>`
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
