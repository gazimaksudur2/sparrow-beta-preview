package controllers

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/items"
	"sparrowPresto/services"
)

// RoutesController exposes dynamic SSR route resolution rules.
type RoutesController struct {
	web.Controller
}

// Get returns how request paths map to CDN fragments.
func (c *RoutesController) Get() {
	app := services.Get()
	if app == nil {
		c.Ctx.Output.SetStatus(http.StatusServiceUnavailable)
		c.Data["json"] = map[string]interface{}{
			"error": "services not initialized",
		}
		_ = c.ServeJSON()
		return
	}

	c.Data["json"] = map[string]interface{}{
		"home_slug":    items.HomeSlug,
		"strategy":     "basename",
		"pattern":      "header + page + footer",
		"cdn_base_url": app.BaseURL,
		"examples": []map[string]string{
			{"path": "/", "page_slug": items.HomeSlug},
			{"path": "/privacy-policy", "page_slug": "privacy-policy"},
			{"path": "/blog/untitled-post-wrurmp", "page_slug": "untitled-post-wrurmp"},
		},
	}
	c.Ctx.Output.SetStatus(http.StatusOK)
	_ = c.ServeJSON()
}
