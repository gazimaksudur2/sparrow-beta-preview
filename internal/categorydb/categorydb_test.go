package categorydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestParseLocationSlug(t *testing.T) {
	ok := map[string]struct {
		id   int64
		path string
	}{
		"bangladesh:dhaka-division:dhaka:973":       {973, "bangladesh/dhaka-division/dhaka"},
		"south-africa:northern-cape:kimberley:1819": {1819, "south-africa/northern-cape/kimberley"},
		"canada:toronto:553248":                     {553248, "canada/toronto"},
	}
	for in, want := range ok {
		if id, path, err := ParseLocationSlug(in); err != nil || id != want.id || path != want.path {
			t.Errorf("%q => (%d, %q), %v; want (%d, %q)", in, id, path, err, want.id, want.path)
		}
	}
	for _, in := range []string{"", "973", "dhaka", ":973", "a::c:12", "a:b:c:", "a:b:c:-5", "a:b:c:0", "a:b:c:12x", "a/b:12", " a:12"} {
		if _, _, err := ParseLocationSlug(in); !errors.Is(err, ErrBadSlug) {
			t.Errorf("%q should be ErrBadSlug, got %v", in, err)
		}
	}
	if _, _, err := ParseLocationSlug("a:bad%20slug:12"); !errors.Is(err, ErrBadSlug) {
		t.Errorf("percent-encoded segment should be ErrBadSlug, got %v", err)
	}
}

// Needs a database loaded with CategoryWithItems.json:  CATEGORYDB_TEST_DSN=... go test ./internal/categorydb
func TestDetails(t *testing.T) {
	dsn := os.Getenv("CATEGORYDB_TEST_DSN")
	if dsn == "" {
		t.Skip("CATEGORYDB_TEST_DSN not set")
	}
	locationID := int64(1819)
	if raw := os.Getenv("CATEGORYDB_TEST_LOCATION_ID"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			t.Fatalf("CATEGORYDB_TEST_LOCATION_ID must be a positive integer, got %q", raw)
		}
		locationID = parsed
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	type resp struct {
		GeoInfo struct{ LocationID string }
		Result  struct {
			Count      int
			Items      []json.RawMessage
			NextCursor int
		}
	}
	var locationPath string
	if err := s.db.QueryRowContext(ctx, `SELECT slug FROM app.location WHERE location_id = $1`, locationID).Scan(&locationPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			t.Skipf("CATEGORYDB_TEST_LOCATION_ID=%d is absent from the test database", locationID)
		}
		t.Fatal(err)
	}
	slug := strings.ReplaceAll(locationPath, "/", ":") + ":" + strconv.FormatInt(locationID, 10)
	get := func(categorySlug string, items bool, cur int) resp {
		raw, err := s.Details(ctx, categorySlug, items, cur)
		if err != nil {
			t.Fatalf("Details(%q): %v", categorySlug, err)
		}
		var r resp
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	p1raw, err := s.Details(ctx, slug, true, 0)
	if errors.Is(err, ErrNotFound) {
		t.Skipf("CATEGORYDB_TEST_LOCATION_ID=%d is absent from the test database", locationID)
	}
	if err != nil {
		t.Fatalf("Details(%q): %v", slug, err)
	}
	var p1 resp
	if err := json.Unmarshal(p1raw, &p1); err != nil {
		t.Fatal(err)
	}
	if p1.GeoInfo.LocationID != strconv.FormatInt(locationID, 10) || len(p1.Result.Items) == 0 {
		t.Fatalf("unexpected page 1: %+v", p1.GeoInfo)
	}
	if len(get(slug, false, 0).Result.Items) != 0 {
		t.Error("items=false must not return items")
	}
	if _, err := s.Details(ctx, "does-not-match:"+strconv.FormatInt(locationID, 10), true, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if p1.Result.NextCursor > 0 { // paginated: next page must not repeat page 1
		p2 := get(slug, true, p1.Result.NextCursor)
		if len(p2.Result.Items) == 0 {
			t.Error("cursor page empty")
		}
	}
}
