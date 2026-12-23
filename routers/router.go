package routers

import (
	"fmt"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/controllers"
	"sparrowPresto/services"
)

// Init registers API, health, and dynamic SSR routes after services have been bootstrapped.
func Init() error {
	if services.Get() == nil {
		return fmt.Errorf("services not initialized before routers.Init")
	}

	web.ErrorController(&controllers.ErrorController{})

	// Compatibility plain-text health probe.
	web.Router("/healthz", &controllers.HealthController{}, "get:Plain;head:Plain")

	// JSON API namespace.
	ns := web.NewNamespace("/api/v1",
		web.NSRouter("/health", &controllers.HealthController{}, "get:Get;head:Get"),
		web.NSRouter("/cache", &controllers.CacheController{}, "get:Get;head:Get"),
		web.NSRouter("/routes", &controllers.RoutesController{}, "get:Get;head:Get"),
		web.NSRouter("/get-activities/:location", &controllers.ActivitiesController{}, "get:Get;head:Get"),
	)
	web.AddNamespace(ns)

	// Category API proxy before dynamic SSR routes.
	web.Router("/v1/category/details/:slug", &controllers.CategoryController{}, "get:Details")

	// Local property pages are served from workspace templates, not CDN fragments.
	web.Router("/refine", &controllers.PropertyListingController{}, "get:Get;head:Get")
	web.Router("/property-listings", &controllers.PropertyListingController{}, "get:Get;head:Get")
	web.Router("/property/:id", &controllers.PropertyDetailsController{}, "get:Get;head:Get")
	web.Router("/property-details/:id", &controllers.PropertyDetailsController{}, "get:Get;head:Get")

	// Dynamic SSR pages (parameterized — avoids /* shadowing /api and /static).
	web.Router("/", &controllers.PageController{}, "get:Get;head:Get")
	web.Router("/:slug", &controllers.PageController{}, "get:Get;head:Get")
	web.Router("/:section/:slug", &controllers.PageController{}, "get:Get;head:Get")

	return nil
}
