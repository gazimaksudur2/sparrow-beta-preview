package controllers

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/services"
)

// HealthController exposes liveness endpoints.
type HealthController struct {
	web.Controller
}

// Get returns API health as JSON.
func (c *HealthController) Get() {
	app := services.Get()
	payload := map[string]interface{}{
		"status":  "ok",
		"service": "sparrowPresto",
	}
	if app != nil {
		payload["cdn_base_url"] = app.BaseURL
		payload["travel_api_url"] = app.TravelAPIURL
	}
	c.Data["json"] = payload
	c.Ctx.Output.SetStatus(http.StatusOK)
	_ = c.ServeJSON()
}

// Plain writes a plain-text health response for /healthz compatibility.
func (c *HealthController) Plain() {
	c.Ctx.Output.Header("Content-Type", "text/plain; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusOK)
	c.Ctx.Output.Body([]byte("ok"))
}
