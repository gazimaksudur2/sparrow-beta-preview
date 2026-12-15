package controllers

import (
	"crypto/subtle"
	"errors"
	"strconv"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/categorydb" // <- use the module path from YOUR go.mod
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
	want := web.AppConfig.DefaultString("xapikey", "")
	got := c.Ctx.Input.Header("X-Api-Key")
	if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		c.fail(401, "unauthorized")
		return
	}
	if CategoryStore == nil {
		c.fail(503, "category database not configured")
		return
	}

	// 2. path: "bangladesh:dhaka-division:dhaka:973" -> 973
	id, err := categorydb.ParseLocationID(c.Ctx.Input.Param(":slug"))
	if err != nil {
		c.fail(400, "invalid category slug")
		return
	}

	// 3. ?items=true|false (boolean flag, not a page size; omitted = no items; "12" -> 400)
	includeItems := false
	switch c.GetString("items") {
	case "true", "1":
		includeItems = true
	case "", "false", "0":
	default:
		c.fail(400, "items must be true or false")
		return
	}

	// 4. optional keyset cursor = previous response's Result.NextCursor
	cursor := 0
	if s := c.GetString("cursor"); s != "" {
		if cursor, err = strconv.Atoi(s); err != nil || cursor < 0 {
			c.fail(400, "invalid cursor")
			return
		}
	}

	raw, err := CategoryStore.Details(c.Ctx.Request.Context(), id, includeItems, cursor)
	switch {
	case errors.Is(err, categorydb.ErrNotFound):
		c.fail(404, "category not found")
	case err != nil:
		logs.Error("[categorydb] id=%d: %v", id, err)
		c.fail(500, "internal error")
	default:
		c.Ctx.Output.Header("Content-Type", "application/json; charset=utf-8")
		c.Ctx.Output.SetStatus(200)
		_ = c.Ctx.Output.Body([]byte(raw)) // database JSON is returned byte-for-byte
	}
}
