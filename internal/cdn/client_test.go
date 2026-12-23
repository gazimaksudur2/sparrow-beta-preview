package cdn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sparrowPresto/internal/cache"
)

func TestFetchOneRequiresHTTP200(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusNoContent} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				if status == http.StatusOK || status == http.StatusCreated {
					_, _ = w.Write([]byte(`{"header":"upstream"}`))
				}
			}))
			defer server.Close()

			responseCache := cache.NewTTLLRU(2, time.Minute)
			client := NewClient(server.URL, responseCache)
			body, err := client.fetchOne(context.Background(), "header")
			if status == http.StatusOK {
				if err != nil || string(body) != `{"header":"upstream"}` {
					t.Fatalf("fetchOne() = %q, %v", body, err)
				}
				if responseCache.Len() != 1 {
					t.Fatal("HTTP 200 response was not cached")
				}
				return
			}
			if err == nil {
				t.Fatalf("fetchOne() accepted HTTP %d response", status)
			}
			if responseCache.Len() != 0 {
				t.Fatalf("HTTP %d response was cached", status)
			}
		})
	}
}
