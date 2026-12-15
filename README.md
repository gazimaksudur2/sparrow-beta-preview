# sparrowPresto (Beego v2 SSR + API)

Beego v2 application that dynamically resolves page routes to CDN JSON
fragments, concurrently fetches header/page/footer, caches the top 3 recent
responses (5-minute TTL), and composes full HTML pages. Home `/` uses the
upstream body markup, replaces property tiles from `tiles_component`, and
renders TravelAPI listings through a local Go template.

## Layout

```
main.go
conf/app.conf
controllers/
routers/
services/
internal/                 # cache, cdn, items, render, travel, home
templates/home/property_tiles.tpl
static/
images/
```

## Config (`conf/app.conf`)

| Key | Purpose |
|-----|---------|
| `cdnbaseurl` | CDN preview root |
| `originurl` | Site host; first label selects CDN folder |
| `travelapiurl` | TravelAPI base (`.../v1`) |
| `travelapiorigin` | `Origin` header on TravelAPI `/location` and `/category/details` |
| `xapikey` | Shared API key for TravelAPI + `/api/v1/get-activities` |
| `pgdsn` | PostgreSQL DSN for the read-only `sparrow_api` role (empty disables category DB) |
| `categoryapiurl` | Optional local base for `/category/details` (`http://localhost:8080/v1`) |

Env overrides: `CDN_BASE_URL`, `ORIGIN_URL`, `TRAVEL_API_URL`, `TRAVEL_API_ORIGIN`, `X_API_KEY`, `PG_DSN`, `CATEGORY_API_URL`, `PORT`.

TravelAPI calls always send `Accept: application/json`, `Origin`, and `X-Api-Key`. Category uses `?items=true` (boolean include-flag — not a page size; omit → empty `Result`, numeric like `12` → 400). Listings are nested (`Result.Items[].Property` / `Partner` / `GeoInfo`); `FeatureImage` resolves via `PropertyImageURL` against `https://imgservice.varoom.com` (`.jpg` → `/640x417/…`, otherwise `/jpg/…`). Home tile hydration probes each final image URL (HEAD, then ranged GET) and only displays listings that return 200/206, then caps with `total_tiles`.

### TravelAPI / activities logs

Server stdout includes prefixed traces (API key values are never logged):

- `[travelapi]` — upstream request start/ok/error with op, URL, status, bytes, elapsed; location slug + category listing counts
- `[home-hydrate]` — per `tiles_block_id` start/ok/empty/error and render summary for `/`
- `[get-activities]` — inbound `/api/v1/get-activities/:location` auth failures and success/error with elapsed

## Dynamic SSR routing

| Request path | Behavior |
|--------------|----------|
| `/` | CDN header + upstream home body (property tile content is cleared and re-rendered from `templates/home/property_tiles.tpl` using each block's `tiles_component` metadata) + CDN footer. Loads `/static/css/home-overrides.css`. |
| other paths | basename → CDN `{slug}.json` as before |

If TravelAPI fails or returns no listings for a block, its stable `tiles_block_id` container remains empty; upstream tile content is not returned.

## JSON API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/health` | Health + CDN base URL |
| GET | `/api/v1/cache` | LRU cache status |
| GET | `/api/v1/routes` | Route resolution rules |
| GET | `/api/v1/get-activities/:location` | TravelAPI category details (`?items=true`). Requires header `X-Api-Key`. |
| GET | `/v1/category/details/:slug` | PostgreSQL-backed category details. Requires `X-Api-Key`; `:slug` must be the upstream colon-delimited location slug plus its numeric location ID (for example `south-africa:northern-cape:kimberley:1819`). Supports `items=true|false|1|0` and a non-negative 32-bit `cursor`. The slug and ID must both match a location in PostgreSQL. |

Invalid authentication returns `401 {"error":"unauthorized"}`; malformed slugs or query parameters return `400`; a valid slug with no matching category data returns `404`; an unavailable database returns `503`; and unexpected database errors return `500`. Success returns the category response JSON shaped by PostgreSQL to match the upstream API; property category breadcrumbs remain sourced from the stored property data.

## Run

```bash
go run .
```

## Scraping and loading categories

Upstream scraping requires office-network access. The scraper reads
`TRAVEL_API_URL`, `TRAVEL_API_ORIGIN`, and `X_API_KEY` from the environment,
falling back to `conf/app.conf`; use `--conf` to select another config file.
Run:

```bash
python3 scripts/scrape_categories.py scripts/locations.txt --conf conf/app.conf --out scraped --delay 2 --debug --skip-existing
python3 db/load_category.py --dsn "<owner-DSN>" scraped/*.json
python3 db/check_roundtrip.py --dsn "<owner-DSN>" scraped/*.json
```

Keep `scraped/*.json` exactly as returned; they are ignored by git. Backups
belong outside the repository, for example
`~/sparrow-scraped-backup/<timestamp>/`.

`--skip-existing` skips a valid `scraped/<resolver-id>.json` that already has
`Result.Items`. Scraper retries timeouts and HTTP 5xx responses with
exponential backoff; `--timeout`, `--connect-timeout`, and `--retries` can
override the defaults.

To add a location, append a keyword (or exact direct `a:b:c:<id>` path), scrape,
then load:

```bash
printf '%s\n' 'Banff, Alberta, Canada' >> scripts/locations.txt
python3 scripts/scrape_categories.py scripts/locations.txt --conf conf/app.conf --out scraped --delay 2 --skip-existing
python3 db/load_category.py --dsn "<owner-DSN>" scraped/*.json
```

`db/testdata/*.json` contains synthetic round-trip fixtures; load them into a
fresh database and check them with `db/check_roundtrip.py` before real data.

Some resolver alternatives returned a related sub-location rather than the
requested destination. These are retained as partial categories, not counted
as coverage of the requested keyword:

| Requested keyword | Actual category | Slug | Location ID | Status |
| --- | --- | --- | ---: | --- |
| Kruger National Park, South Africa | Nyalaland Wilderness Trail, Kruger National Park, Limpopo, South Africa | `south-africa/limpopo/kruger-national-park/nyalaland-wilderness-trail` | 553248621532476806 | related/partial |
| Serengeti National Park, Tanzania | Mara, Tanzania | `tanzania/mara` | 553248635997986403 | related/partial |
| Lapland, Finland | Pohjois-Lappi, Finland | `finland/pohjois-lappi` | 553248635975750335 | related/partial |
| The Dolomites, Italy | Marmolada, Italy | `italy/marmolada` | 6341746 | related/partial |
| Ha Long Bay / Lan Ha Bay, Vietnam | Luon Cave, Ha Long, Quang Ninh (province), Vietnam | `vietnam/quang-ninh-province/ha-long/luon-cave` | 553248634335820464 | related/partial |
| Norwegian Fjords, Norway | Norway | `norway` | 138 | related/partial |
| Sapa, Vietnam | Lao Cai, Vietnam | `vietnam/lao-cai` | 6257638 | related/partial |
| Scottish Highlands, Scotland | Northern Highlands, Scotland, United Kingdom | `united-kingdom/scotland/northern-highlands` | 3000655551 | related/partial |
| Khulna | Khulna Division, Bangladesh | `bangladesh/khulna-division` | 553248635975177393 | related/partial |
| Sydney, New South Wales, Australia | Frog Conservation Area, Sydney, New South Wales, Australia | `australia/new-south-wales/sydney/frog-conservation-area` | 623448389216702464 | related/partial |

## Smoke test

```bash
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/privacy-policy
curl -s http://localhost:8080/healthz
curl -s http://localhost:8080/api/v1/health
curl -s -o /dev/null -w "%{http_code}\n" -H 'X-Api-Key: wrong' http://localhost:8080/api/v1/get-activities/ontario
curl -s -H 'X-Api-Key: changeme' http://localhost:8080/api/v1/get-activities/ontario
curl -s -H 'X-Api-Key: changeme' 'http://localhost:8080/v1/category/details/south-africa:northern-cape:kimberley:1819?items=true' | jq '{count:.Result.Count,items:(.Result.Items|length),location:.GeoInfo.LocationID}'
curl -s -o /dev/null -w "%{http_code}\n" -H 'X-Api-Key: wrong' 'http://localhost:8080/v1/category/details/south-africa:northern-cape:kimberley:1819?items=true'
```

## Cache

In-memory LRU, max size **3**, TTL **5 minutes**, keyed by fragment slug.

# Upgrading an existing demo database to this schema

The schema gained columns (`extra`, `breadcrumbs`, `categories`, `city`, `country`, ...) and the
category functions were fixed (crash when a breadcrumb chain contains several `city` entries).
Because everything in the DB is derived from `scraped/*.json`, the simplest upgrade is a rebuild:

    docker compose down -v && docker compose up -d      # re-applies db/schema.sql + db/roles.sql
    python3 db/load_category.py --dsn "<owner-DSN>" scraped/*.json

`scraped/*.json` must be the payloads exactly as the upstream API returned them (the loader never needs them edited).