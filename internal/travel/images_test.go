package travel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImageURLReachable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("img"))
	})
	mux.HandleFunc("/missing.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/head-denied.jpg", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("img"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := srv.Client()
	ctx := context.Background()
	if !ImageURLReachable(ctx, client, srv.URL+"/ok.jpg") {
		t.Fatal("expected ok.jpg reachable")
	}
	if ImageURLReachable(ctx, client, srv.URL+"/missing.jpg") {
		t.Fatal("expected missing.jpg unreachable")
	}
	if !ImageURLReachable(ctx, client, srv.URL+"/head-denied.jpg") {
		t.Fatal("expected head-denied.jpg reachable via GET fallback")
	}
	if ImageURLReachable(ctx, client, "") {
		t.Fatal("empty url should be unreachable")
	}
}

func TestFilterByReachableImages(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/640x417/good.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/640x417/bad.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/jpg/token-ok", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	listings := []Listing{
		{ID: "1", Property: ListingProperty{FeatureImage: "bad.jpg", PropertyName: "Bad"}},
		{ID: "2", Property: ListingProperty{FeatureImage: "good.jpg", PropertyName: "Good"}},
		{ID: "3", Property: ListingProperty{FeatureImage: "token-ok", PropertyName: "Token"}},
		{ID: "4", Property: ListingProperty{FeatureImage: "missing-also.jpg", PropertyName: "Missing"}},
	}
	got := FilterByReachableImages(context.Background(), srv.URL, listings, 2)
	if len(got) != 2 {
		t.Fatalf("kept=%d want 2: %#v", len(got), got)
	}
	if got[0].ID != "2" || got[1].ID != "3" {
		t.Fatalf("order/ids %#v", got)
	}
}
