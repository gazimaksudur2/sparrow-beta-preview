#!/usr/bin/env python3
"""Scrape category-details JSON from the real TravelAPI for a list of locations.

  export TRAVEL_API_URL=https://<host>/v1      # same value as conf `travelapiurl`
  export TRAVEL_API_ORIGIN=rentbyowner.com     # same as `travelapiorigin`
  export X_API_KEY=...                         # the REAL key (same as the running app's X_API_KEY)
  python scripts/scrape_categories.py scripts/locations.txt --out scraped [--debug]
  python db/load_category.py --dsn "$PG_DSN" scraped/*.json

locations.txt, one entry per line (# comments allowed). Two forms:
  Kimberley, South Africa                          -> resolved via GET /location?keyword=...
  south-africa:northern-cape:kimberley:1819        -> used directly (skips the resolver; handy if it misbehaves)
Keyword entries use the resolver's LocationSlug as-is (it may already include the ID).
The LocationID determines the saved filename. Direct entries are sent as written.
Failures print the HTTP status, the URL (never the key) and the start of the response body.
"""
import argparse, json, os, re, sys, time, urllib.error, urllib.parse, urllib.request

BASE = os.environ.get("TRAVEL_API_URL", "").rstrip("/")
HEADERS = {"Accept": "application/json", "Origin": os.environ.get("TRAVEL_API_ORIGIN", ""),
           "X-Api-Key": os.environ.get("X_API_KEY", "")}
DIRECT = re.compile(r"^[A-Za-z0-9._\-]+(:[A-Za-z0-9._\-]+)*:\d+$")    # a:b:c:<numeric id>


class ApiError(Exception):
    pass


def snippet(b, n=300):
    s = b.decode("utf-8", "replace") if isinstance(b, bytes) else str(b)
    return " ".join(s.split())[:n]


def get(url, debug=False):
    if debug:
        print(f"  GET {url}", file=sys.stderr)
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=30) as r:
            body = r.read()
            if debug:
                print(f"  -> {r.status}, {len(body)} bytes", file=sys.stderr)
    except urllib.error.HTTPError as e:
        raise ApiError(f"HTTP {e.code} for {url} :: {snippet(e.read())}")
    except urllib.error.URLError as e:
        raise ApiError(f"cannot reach {url} :: {e.reason}")
    try:
        return json.loads(body)
    except ValueError:
        raise ApiError(f"non-JSON response from {url} :: {snippet(body)}")


def resolve(keyword, debug):
    data = get(f"{BASE}/location?keyword={urllib.parse.quote(keyword)}", debug)
    geo = data.get("GeoInfo") or {}
    slug, lid = geo.get("LocationSlug") or geo.get("Slug"), geo.get("LocationID")
    if not slug or not lid:
        raise ApiError(f"location response for {keyword!r} lacks LocationSlug/LocationID :: {snippet(json.dumps(data))}")
    return slug.strip("/").replace("/", ":"), str(lid)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("locations")
    ap.add_argument("--out", default="scraped")
    ap.add_argument("--delay", type=float, default=1.0, help="seconds between requests (be polite)")
    ap.add_argument("--debug", action="store_true", help="print every URL + status (never the API key)")
    a = ap.parse_args()
    missing = [k for k, v in (("TRAVEL_API_URL", BASE), ("TRAVEL_API_ORIGIN", HEADERS["Origin"]),
                              ("X_API_KEY", HEADERS["X-Api-Key"])) if not v]
    if missing:
        sys.exit("set env vars: " + ", ".join(missing))
    os.makedirs(a.out, exist_ok=True)
    failed = 0
    for line in open(a.locations):
        kw = line.strip()
        if not kw or kw.startswith("#"):
            continue
        try:
            if DIRECT.match(kw):
                path = kw
                location_id = kw.rsplit(":", 1)[1]
            else:
                path, location_id = resolve(kw, a.debug)
            time.sleep(a.delay)
            data = get(f"{BASE}/category/details/{path}?items=true", a.debug)
            n = len(data.get("Result", {}).get("Items", []))
            fn = os.path.join(a.out, f"{location_id}.json")
            json.dump(data, open(fn, "w"), ensure_ascii=False, indent=1)
            print(f"ok   {kw!r:40} -> {path} [LocationID {location_id}]  ({n} items) -> {fn}")
        except ApiError as e:
            failed += 1
            print(f"FAIL {kw!r}: {e}", file=sys.stderr)
        time.sleep(a.delay)
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()