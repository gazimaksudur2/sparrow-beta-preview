package controllers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/items"
	"sparrowPresto/internal/render"
	"sparrowPresto/services"
)

const requestTimeout = 10 * time.Second

// PageController serves SSR HTML with dynamic CDN page resolution.
type PageController struct {
	web.Controller
}

// Get renders header + page + footer HTML for the requested path.
func (c *PageController) Get() {
	app := services.Get()
	if app == nil {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte("services not initialized"))
		return
	}

	path := c.Ctx.Request.URL.Path
	fragments, ok := items.Fragments(path)
	if !ok {
		writeNotFound(&c.Controller)
		return
	}

	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), requestTimeout)
	defer cancel()

	results := app.CDN.FetchAll(ctx, fragments)
	bySlug := make(map[string][]byte, len(fragments))
	for _, res := range results {
		if res.Err != nil {
			status := http.StatusBadGateway
			if errors.Is(res.Err, context.DeadlineExceeded) || errors.Is(res.Err, context.Canceled) {
				status = http.StatusGatewayTimeout
			} else if strings.Contains(res.Err.Error(), "CDN 404") {
				status = http.StatusNotFound
			}
			if status == http.StatusNotFound {
				writeNotFound(&c.Controller)
				return
			}
			c.Ctx.Output.SetStatus(status)
			c.Ctx.Output.Body([]byte(fmt.Sprintf("failed to load fragment %q: %v", res.Slug, res.Err)))
			return
		}
		bySlug[res.Slug] = res.Body
	}

	headerBody, ok := bySlug["header"]
	if !ok {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte("missing header fragment"))
		return
	}
	footerBody, ok := bySlug["footer"]
	if !ok {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte("missing footer fragment"))
		return
	}

	var pageSlug string
	for _, slug := range fragments {
		if slug != "header" && slug != "footer" {
			pageSlug = slug
			break
		}
	}
	pageBody, ok := bySlug[pageSlug]
	if !ok {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte("missing page fragment"))
		return
	}

	var extraCSS []string
	if pageSlug == items.HomeSlug {
		extraCSS = append(extraCSS, "/static/css/home-overrides.css")
	}

	html, err := render.Compose(headerBody, pageBody, footerBody, extraCSS...)
	if err != nil {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte(fmt.Sprintf("render error: %v", err)))
		return
	}

	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusOK)
	if c.Ctx.Input.Method() == http.MethodHead {
		return
	}
	c.Ctx.Output.Body(html)
}
