package controllers

import (
	"errors"
	"strconv"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/categorydb"
	"sparrowPresto/services"
)

// CategoryStore is assigned once in main.go after categorydb.Open().
var CategoryStore *categorydb.Store

// CategoryController serves GET /v1/category/details/:slug  (same contract as the upstream TravelAPI).
type CategoryController struct{ web.Controller }

func (c *CategoryController) fail(status int, msg string) {
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = map[string]string{"error": msg}
	_ = c.ServeJSON()
}

func (c *CategoryController) Details() {
	// 1. auth: same shared key your app already uses (conf `xapikey`)
	app := services.Get()
	want := ""
	if app != nil {
		want = app.APIKey
	}
	got := c.Ctx.Input.Header("X-Api-Key")
	if !authorizeAPIKey(got, want) {
		c.fail(401, "unauthorized")
		return
	}
	slug := c.Ctx.Input.Param(":slug")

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

	if CategoryStore == nil {
		c.fail(503, "category database not configured")
		return
	}

	raw, err := CategoryStore.Details(c.Ctx.Request.Context(), slug, includeItems, cursor)
	switch {
	case errors.Is(err, categorydb.ErrBadSlug):
		c.fail(400, "invalid category slug")
	case errors.Is(err, categorydb.ErrNotFound):
		c.fail(404, "category not found")
	case err != nil:
		logs.Error("[categorydb] slug=%q: %v", slug, err)
		c.fail(500, "internal error")
	default:
		c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
		c.Ctx.Output.SetStatus(200)
		_ = c.Ctx.Output.Body([]byte(raw)) // database JSON is returned byte-for-byte
	}
}
