package controllers

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/services"
)

const activitiesTimeout = 20 * time.Second

// ActivitiesController proxies TravelAPI category details for a location keyword.
type ActivitiesController struct {
	web.Controller
}

// Get handles GET /api/v1/get-activities/:location
func (c *ActivitiesController) Get() {
	start := time.Now()
	app := services.Get()
	if app == nil || app.Travel == nil {
		log.Printf("[get-activities] unavailable")
		c.Ctx.Output.SetStatus(http.StatusServiceUnavailable)
		c.Data["json"] = map[string]string{"error": "services not initialized"}
		_ = c.ServeJSON()
		return
	}

	location := strings.TrimSpace(c.Ctx.Input.Param(":location"))
	if !authorizeAPIKey(c.Ctx.Input.Header("X-Api-Key"), app.APIKey) {
		log.Printf("[get-activities] unauthorized location=%q remote=%s", location, c.Ctx.Input.IP())
		c.Ctx.Output.SetStatus(http.StatusUnauthorized)
		c.Data["json"] = map[string]string{"error": "unauthorized"}
		_ = c.ServeJSON()
		return
	}

	if location == "" {
		log.Printf("[get-activities] bad request: empty location")
		c.Ctx.Output.SetStatus(http.StatusBadRequest)
		c.Data["json"] = map[string]string{"error": "location is required"}
		_ = c.ServeJSON()
		return
	}

	log.Printf("[get-activities] start location=%q", location)
	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), activitiesTimeout)
	defer cancel()

	cat, err := app.Travel.GetActivities(ctx, location)
	if err != nil {
		log.Printf("[get-activities] error location=%q elapsed=%s err=%v",
			location, time.Since(start).Round(time.Millisecond), err)
		c.Ctx.Output.SetStatus(http.StatusBadGateway)
		c.Data["json"] = map[string]string{"error": err.Error()}
		_ = c.ServeJSON()
		return
	}

	listings := 0
	if cat != nil {
		listings = len(cat.Result.Listings())
	}
	log.Printf("[get-activities] ok location=%q listings=%d result_count=%d elapsed=%s",
		location, listings, cat.Result.Count, time.Since(start).Round(time.Millisecond))
	c.Data["json"] = cat
	c.Ctx.Output.SetStatus(http.StatusOK)
	_ = c.ServeJSON()
}
