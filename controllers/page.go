package controllers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/home"
	"sparrowPresto/internal/items"
	"sparrowPresto/internal/render"
	"sparrowPresto/services"
)

const requestTimeout = 10 * time.Second
const homeRequestTimeout = 25 * time.Second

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

	var pageSlug string
	for _, slug := range fragments {
		if slug != "header" && slug != "footer" {
			pageSlug = slug
			break
		}
	}

	timeout := requestTimeout
	if pageSlug == items.HomeSlug {
		timeout = homeRequestTimeout
	}
	ctx, cancel := context.WithTimeout(c.Ctx.Request.Context(), timeout)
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
	pageBody, ok := bySlug[pageSlug]
	if !ok {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte("missing page fragment"))
		return
	}

	var extraCSS []string
	var extraJS []string
	if pageSlug == items.HomeSlug {
		extraCSS = append(extraCSS, "/static/css/home-overrides.css?v=5")
		extraJS = append(extraJS, "/static/js/home-interactions.js?v=2")
		homePage, err := prepareHomePage(ctx, app, pageBody)
		if err != nil {
			c.Ctx.Output.SetStatus(http.StatusInternalServerError)
			c.Ctx.Output.Body([]byte(fmt.Sprintf("home render error: %v", err)))
			return
		}
		pageBody = homePage
	}

	html, err := render.ComposeWithAssets(headerBody, pageBody, footerBody, extraCSS, extraJS)
	if err != nil {
		c.Ctx.Output.SetStatus(http.StatusInternalServerError)
		c.Ctx.Output.Body([]byte(fmt.Sprintf("render error: %v", err)))
		return
	}
	writeHTML(c, html)
}

func prepareHomePage(ctx context.Context, app *services.App, cdnHome []byte) ([]byte, error) {
	parsed, err := home.ParseCDN(cdnHome)
	if err != nil {
		return nil, err
	}
	root, err := home.RepoRoot()
	if err != nil {
		return nil, err
	}
	bodyHTML, err := home.LoadStaticBody(root)
	if err != nil {
		return nil, err
	}
	bodyHTML, err = home.HydrateBody(ctx, bodyHTML, parsed.TilesComponent, app.Travel)
	if err != nil {
		return nil, err
	}
	return home.BuildPageJSON(cdnHome, bodyHTML)
}

func writeHTML(c *PageController, html []byte) {
	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusOK)
	if c.Ctx.Input.Method() == http.MethodHead {
		return
	}
	c.Ctx.Output.Body(html)
}
