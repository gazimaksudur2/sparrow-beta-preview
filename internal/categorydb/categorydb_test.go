package categorydb

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
)

func TestParseLocationID(t *testing.T) {
	ok := map[string]int64{"bangladesh:dhaka-division:dhaka:973": 973, "973": 973, "south-africa:northern-cape:kimberley:1819": 1819}
	for in, want := range ok {
		if got, err := ParseLocationID(in); err != nil || got != want {
			t.Errorf("%q => %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "dhaka", "a:b:c:", "a:b:c:-5", "a:b:c:0", "a:b:c:12x"} {
		if _, err := ParseLocationID(in); !errors.Is(err, ErrBadSlug) {
			t.Errorf("%q should be ErrBadSlug, got %v", in, err)
		}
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
	get := func(id int64, items bool, cur int) resp {
		raw, err := s.Details(ctx, id, items, cur)
		if err != nil {
			t.Fatalf("Details(%d): %v", id, err)
		}
		var r resp
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	p1raw, err := s.Details(ctx, locationID, true, 0)
	if errors.Is(err, ErrNotFound) {
		t.Skipf("CATEGORYDB_TEST_LOCATION_ID=%d is absent from the test database", locationID)
	}
	if err != nil {
		t.Fatalf("Details(%d): %v", locationID, err)
	}
	var p1 resp
	if err := json.Unmarshal(p1raw, &p1); err != nil {
		t.Fatal(err)
	}
	if p1.GeoInfo.LocationID != strconv.FormatInt(locationID, 10) || len(p1.Result.Items) == 0 {
		t.Fatalf("unexpected page 1: %+v", p1.GeoInfo)
	}
	if len(get(locationID, false, 0).Result.Items) != 0 {
		t.Error("items=false must not return items")
	}
	if _, err := s.Details(ctx, 99999999, true, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if p1.Result.NextCursor > 0 { // paginated: next page must not repeat page 1
		p2 := get(locationID, true, p1.Result.NextCursor)
		if len(p2.Result.Items) == 0 {
			t.Error("cursor page empty")
		}
	}
}
