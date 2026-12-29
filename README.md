# sparrowPresto

A Go and Beego v2 assignment that renders travel pages on the server. The
home page combines HTML from a CDN with property cards populated by TravelAPI.
Search results and property details use local page templates.

## Run locally

Use Go 1.24.2 or newer. From the repository root, check the settings in
`conf/app.conf`, then run the tests and start the server.

```bash
go test ./...
go run .
```

Open [the home page](http://localhost:8080/) or
[search for Ontario](http://localhost:8080/refine?search=Ontario&pax=2).
The default port is 8080. Live pages depend on access to the configured
upstream services. To check the server independently, run
`curl -i http://localhost:8080/healthz` in another terminal.

## Project layout

| Path | Responsibility |
| --- | --- |
| `main.go` | Starts Beego and mounts `static/` and `images/` |
| `services/` | Reads configuration and initializes shared clients and cache |
| `routers/` | Maps HTTP paths to controllers |
| `controllers/` | Validates requests and returns HTML or JSON |
| `internal/items/`, `internal/cdn/`, `internal/cache/` | Resolve fragment names, fetch JSON concurrently and cache up to three fragments for five minutes each |
| `internal/home/`, `internal/render/` | Populate home page tiles, render shared cards and assemble HTML |
| `internal/travel/` | Calls TravelAPI and prepares listing data for display |

## Where templates belong

```text
templates/
├── errors/
│   ├── 404.html
│   └── 5xx.html
├── partials/
│   └── property_tiles.tpl
└── property/
    ├── details.html
    └── listings.html
```

Group complete pages by feature, keep error responses together and put
reusable HTML fragments in `partials/`. For example, edit
`property/listings.html` to change the search page layout. Edit
`partials/property_tiles.tpl` to change the cards on both the home page and
search results.

A `home/` folder would make sense for templates used only by the home page.
Here the CDN supplies the home body, header and footer. The saved markup in
`examples/home-body.html` is a reference copy. Editing it has no effect on
the running application.

Beego auto-rendering is disabled. The Go code loads templates explicitly,
so moving a template also requires updating its lookup path. See
`internal/home/page.go` for cards, `controllers/property_pages.go` for
property pages and `controllers/errors.go` for error pages.

## Config (`conf/app.conf`)

| Key | Purpose |
|-----|---------|
| `cdnbaseurl` | CDN preview root |
| `originurl` | Site host; first label selects CDN folder |
| `travelapiurl` | TravelAPI base (`.../v1`) |
| `travelapiorigin` | `Origin` header on TravelAPI `/location` and `/category/details` |
| `xapikey` | Shared API key for TravelAPI + `/api/v1/get-activities` |
| `categoryapiurl` | Upstream TravelAPI base for `/category/details` and `/listing/details`; defaults to `travelapiurl` when empty |

Env overrides: `CDN_BASE_URL`, `ORIGIN_URL`, `TRAVEL_API_URL`, `TRAVEL_API_ORIGIN`, `X_API_KEY`, `CATEGORY_API_URL`, `PORT`.

TravelAPI calls always send `Accept: application/json`, `Origin`, and `X-Api-Key`. Category uses `items=1` to include listings. Home property cards use local images from `/images/1.jpg` through `/images/4.jpg`, while retaining API-provided listing details and seven-night price totals.

## Dynamic SSR routing

| Request path | Behavior |
|--------------|----------|
| `/` | CDN header + upstream home body (property tile content is cleared and re-rendered from `templates/partials/property_tiles.tpl` using each block's `tiles_component` metadata) + CDN footer. Loads `/static/css/home-overrides.css`. |
| `/refine?search=...&dateStart=YYYY-MM-DD&dateEnd=YYYY-MM-DD&pax=2` | Complete local listing page from `templates/property/listings.html`; applies supported API filters and renders cards using `templates/partials/property_tiles.tpl`. Dates are retained in the URL but do not filter availability. Property-detail location breadcrumbs can add `location_slug` and `location_id` to browse that exact API category; filters and pagination preserve both. |
| `/property/:id?destination=...` | Complete local property details page from `templates/property/details.html`; retrieves one listing by the category API's listing ID. `/property-listings` and `/property-details/:id` remain compatibility aliases. |
| `/:slug` or `/:section/:slug` | For eligible paths, the last segment selects the CDN page fragment `{slug}.json`, combined with the header and footer |

If TravelAPI fails or returns no listings for a block, its stable `tiles_block_id` container remains empty; upstream tile content is not returned.

The listing page accepts `guests`, `min_price`, `max_price`, `pet_friendly`, `eco_friendly`, `amenities`, and `property_type` query parameters. Use commas between amenity IDs and hyphens between property type IDs. Home-search dates are carried to the page for display, but the current API does not filter availability by dates. Price filters and rendered prices use the API's USD-per-night amounts.

## JSON API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/health` | Health + CDN base URL |
| GET | `/api/v1/cache` | LRU cache status |
| GET | `/api/v1/routes` | Route resolution rules |
| GET | `/api/v1/get-activities/:location` | TravelAPI category details (`?items=true`). Requires header `X-Api-Key`. |
| GET | `/v1/category/details/:slug` | Authenticated proxy to the configured upstream category API. Requires `X-Api-Key`; `:slug` is the upstream colon-delimited location slug plus its numeric location ID (for example `south-africa:northern-cape:kimberley:1819`). Supports `items=true|false|1|0` and a `cursor` from the previous response’s `Result.NextCursor` (up to 100 bytes). The upstream response is returned without reshaping. |

Invalid authentication returns `401 {"error":"unauthorized"}`; malformed slugs or query parameters return `400`; unavailable services return `503`; and upstream failures return `502`.
