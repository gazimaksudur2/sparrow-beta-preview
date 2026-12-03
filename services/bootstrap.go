package services

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/cache"
	"sparrowPresto/internal/cdn"
)

const (
	DefaultCacheMaxSize = 3
	DefaultCacheTTL     = 5 * time.Minute
)

// App holds process-wide dependencies shared by Beego controllers.
type App struct {
	BaseURL string
	Cache   *cache.TTLLRU
	CDN     *cdn.Client
}

var (
	mu      sync.RWMutex
	current *App
)

// Init reads CDN base URL config and wires the CDN client + response cache.
func Init() (*App, error) {
	baseURL, err := resolveBaseURL()
	if err != nil {
		return nil, err
	}
	
	responseCache := cache.NewTTLLRU(DefaultCacheMaxSize, DefaultCacheTTL)
	cdnClient := cdn.NewClient(baseURL, responseCache)

	app := &App{
		BaseURL: baseURL,
		Cache:   responseCache,
		CDN:     cdnClient,
	}

	mu.Lock()
	current = app
	mu.Unlock()
	return app, nil
}

// Get returns the initialized application services.
func Get() *App {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

func resolveBaseURL() (string, error) {
	baseURL := strings.TrimSpace(os.Getenv("CDN_BASE_URL"))
	if baseURL == "" {
		var err error
		baseURL, err = web.AppConfig.String("cdnbaseurl")
		if err != nil {
			return "", fmt.Errorf("read cdnbaseurl: %w", err)
		}
		baseURL = strings.TrimSpace(baseURL)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		return "", fmt.Errorf("cdnbaseurl is required (conf/app.conf or CDN_BASE_URL)")
	}
	originURL := strings.TrimSpace(os.Getenv("ORIGIN_URL"))
	if originURL == "" {
		var err error
		originURL, err = web.AppConfig.String("originurl")
		if err != nil {
			return "", fmt.Errorf("read originurl: %w", err)
		}
		originURL = strings.TrimSpace(originURL)
	}
	trimmed_origin := strings.Trim(originURL, "/")
	if trimmed_origin == "" {
		return "", fmt.Errorf("originurl is required (conf/app.conf or ORIGIN_URL)")
	}
	origin_parts := strings.Split(trimmed_origin, ".")
	if len(origin_parts) < 2 {
		return "", fmt.Errorf("originurl must be a valid domain (e.g., example.com)")
	}
	return baseURL + "/" + origin_parts[0], nil
}