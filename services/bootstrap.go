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
	"sparrowPresto/internal/travel"
)

const (
	DefaultCacheMaxSize = 3
	DefaultCacheTTL     = 5 * time.Minute
)

// App holds process-wide dependencies shared by Beego controllers.
type App struct {
	BaseURL         string
	TravelAPIURL    string
	TravelAPIOrigin string
	APIKey          string
	PGDSN           string
	CategoryAPIURL  string
	Cache           *cache.TTLLRU
	CDN             *cdn.Client
	Travel          *travel.Client
}

var (
	mu      sync.RWMutex
	current *App
)

// Init reads config and wires CDN + TravelAPI clients and response cache.
func Init() (*App, error) {
	baseURL, err := resolveBaseURL()
	if err != nil {
		return nil, err
	}

	travelURL, err := configOrEnv("TRAVEL_API_URL", "travelapiurl")
	if err != nil {
		return nil, err
	}
	travelURL = strings.TrimRight(strings.TrimSpace(travelURL), "/")
	if travelURL == "" {
		return nil, fmt.Errorf("travelapiurl is required")
	}

	travelOrigin, err := configOrEnv("TRAVEL_API_ORIGIN", "travelapiorigin")
	if err != nil {
		return nil, err
	}
	travelOrigin = strings.TrimSpace(travelOrigin)
	if travelOrigin == "" {
		return nil, fmt.Errorf("travelapiorigin is required")
	}

	apiKey, err := configOrEnv("X_API_KEY", "xapikey")
	if err != nil {
		return nil, err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("xapikey is required")
	}

	pgdsn, err := optionalConfigOrEnv("PG_DSN", "pgdsn")
	if err != nil {
		return nil, err
	}
	categoryAPIURL, err := optionalConfigOrEnv("CATEGORY_API_URL", "categoryapiurl")
	if err != nil {
		return nil, err
	}
	categoryAPIURL = strings.TrimRight(strings.TrimSpace(categoryAPIURL), "/")

	responseCache := cache.NewTTLLRU(DefaultCacheMaxSize, DefaultCacheTTL)
	cdnClient := cdn.NewClient(baseURL, responseCache)
	travelClient := travel.NewClient(travelURL, travelOrigin, apiKey)
	travelClient.SetCategoryBaseURL(categoryAPIURL)

	app := &App{
		BaseURL:         baseURL,
		TravelAPIURL:    travelURL,
		TravelAPIOrigin: travelOrigin,
		APIKey:          apiKey,
		PGDSN:           pgdsn,
		CategoryAPIURL:  categoryAPIURL,
		Cache:           responseCache,
		CDN:             cdnClient,
		Travel:          travelClient,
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

func configOrEnv(envKey, confKey string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v, nil
	}
	v, err := web.AppConfig.String(confKey)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", confKey, err)
	}
	return v, nil
}

func optionalConfigOrEnv(envKey, confKey string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v, nil
	}
	v, err := web.AppConfig.String(confKey)
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(v), nil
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
	trimmedOrigin := strings.Trim(originURL, "/")
	if trimmedOrigin == "" {
		return "", fmt.Errorf("originurl is required (conf/app.conf or ORIGIN_URL)")
	}
	originParts := strings.Split(trimmedOrigin, ".")
	if len(originParts) < 2 {
		return "", fmt.Errorf("originurl must be a valid domain (e.g., example.com)")
	}
	return baseURL + "/" + originParts[0], nil
}
