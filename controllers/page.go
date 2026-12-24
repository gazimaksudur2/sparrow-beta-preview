package controllers

import (
	"context"
	"errors"
	"log"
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
		log.Printf("[page] services are not initialized")
		writeServerError(&c.Controller, http.StatusInternalServerError)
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
			log.Printf("[page] failed to load fragment %q: %v", res.Slug, res.Err)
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
			writeServerError(&c.Controller, status)
			return
		}
		bySlug[res.Slug] = res.Body
	}

	headerBody, ok := bySlug["header"]
	if !ok {
		log.Printf("[page] missing header fragment")
		writeServerError(&c.Controller, http.StatusInternalServerError)
		return
	}
	footerBody, ok := bySlug["footer"]
	if !ok {
		log.Printf("[page] missing footer fragment")
		writeServerError(&c.Controller, http.StatusInternalServerError)
		return
	}
	pageBody, ok := bySlug[pageSlug]
	if !ok {
		log.Printf("[page] missing page fragment %q", pageSlug)
		writeServerError(&c.Controller, http.StatusInternalServerError)
		return
	}

	var extraCSS []string
	var extraJS []string
	if pageSlug == items.HomeSlug {
		extraCSS = append(extraCSS, "/static/css/home-overrides.css?v=12")
		extraJS = append(extraJS, "/static/js/home-interactions.js?v=9")
		homePage, err := prepareHomePage(ctx, app, pageBody)
		if err != nil {
			log.Printf("[page] home render error: %v", err)
			writeServerError(&c.Controller, http.StatusInternalServerError)
			return
		}
		pageBody = homePage
	}

	html, err := render.ComposeWithAssets(headerBody, pageBody, footerBody, extraCSS, extraJS)
	if err != nil {
		log.Printf("[page] compose error: %v", err)
		writeServerError(&c.Controller, http.StatusInternalServerError)
		return
	}
	writeHTML(c, html)
}

func prepareHomePage(ctx context.Context, app *services.App, cdnHome []byte) ([]byte, error) {
	parsed, err := home.ParseCDN(cdnHome)
	if err != nil {
		return nil, err
	}
	bodyHTML, err := home.HydrateBody(ctx, parsed.Body.Content, parsed.TilesComponent, app.Travel)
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
