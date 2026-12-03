package controllers

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/services"
)

// CacheController exposes CDN response-cache status as JSON.
type CacheController struct {
	web.Controller
}

// Get returns current LRU cache stats.
// @Title Cache Status
// @Description Fragment response cache status
// @Success 200 {object} map[string]interface{}
// @router / [get]
func (c *CacheController) Get() {
	app := services.Get()
	if app == nil || app.Cache == nil {
		c.Ctx.Output.SetStatus(http.StatusServiceUnavailable)
		c.Data["json"] = map[string]interface{}{
			"error": "cache not initialized",
		}
		_ = c.ServeJSON()
		return
	}

	keys := app.Cache.Keys()
	c.Data["json"] = map[string]interface{}{
		"max_size":     app.Cache.MaxSize(),
		"ttl_seconds":  int(app.Cache.TTL().Seconds()),
		"size":         len(keys),
		"keys":         keys,
		"most_recent":  firstOrEmpty(keys),
		"least_recent": lastOrEmpty(keys),
	}
	c.Ctx.Output.SetStatus(http.StatusOK)
	_ = c.ServeJSON()
}

func firstOrEmpty(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func lastOrEmpty(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return keys[len(keys)-1]
}
