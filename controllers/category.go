package controllers

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/services"
)

const categoryDetailsTimeout = 20 * time.Second

// CategoryController proxies GET /v1/category/details/:slug to the configured TravelAPI.
type CategoryController struct{ web.Controller }

func (c *CategoryController) fail(status int, msg string) {
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = map[string]string{"error": msg}
	_ = c.ServeJSON()
}

func (c *CategoryController) Details() {
	app := services.Get()
	if app == nil || app.Travel == nil {
		c.fail(503, "services not initialized")
		return
	}
	want := app.APIKey
	got := c.Ctx.Input.Header("X-Api-Key")
	if !authorizeAPIKey(got, want) {
		c.fail(401, "unauthorized")
		return
	}
	slug := c.Ctx.Input.Param(":slug")
	if !validCategorySlug(slug) {
		c.fail(400, "invalid category slug")
		return
	}

	// ?items=true|false (boolean flag, not a page size; omitted = no items; "12" -> 400)
	includeItems := false
	switch c.GetString("items") {
	case "true", "1":
		includeItems = true
	case "", "false", "0":
	default:
		c.fail(400, "items must be true or false")
		return
	}

	// Optional keyset cursor = previous response's Result.NextCursor.
	cursor := 0
	if s := c.GetString("cursor"); s != "" {
		parsed, err := strconv.ParseInt(s, 10, 32)
		if err != nil || parsed < 0 {
			c.fail(400, "invalid cursor")
			return
		}
		cursor = int(parsed)
	}

	query := url.Values{}
	query.Set("items", strconv.FormatBool(includeItems))
	if c.GetString("cursor") != "" {
		query.Set("cursor", strconv.Itoa(cursor))
	}
	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), categoryDetailsTimeout)
	defer cancel()

	raw, err := app.Travel.CategoryDetailsJSON(ctx, slug, query)
	if err != nil {
		logs.Error("[categoryapi] slug=%q: %v", slug, err)
		c.fail(502, "category API request failed")
		return
	}

	c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
	c.Ctx.Output.SetStatus(200)
	_ = c.Ctx.Output.Body(raw)
}

func validCategorySlug(slug string) bool {
	parts := strings.Split(slug, ":")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
				return false
			}
		}
	}
	id, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
	return err == nil && id > 0
}
