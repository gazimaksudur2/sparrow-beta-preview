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
Keyword entries use the resolver's LocationSlug, adding its LocationID only when absent.
The resolver's LocationID determines the saved filename. Direct entries are sent as written.
Failures print the HTTP status, the URL (never the key) and the start of the response body.
"""
import argparse, json, os, re, sys, time, urllib.error, urllib.parse, urllib.request

BASE = os.environ.get("TRAVEL_API_URL", "").rstrip("/")
HEADERS = {"Accept": "application/json", "Origin": os.environ.get("TRAVEL_API_ORIGIN", ""),
           "X-Api-Key": os.environ.get("X_API_KEY", "")}
DIRECT = re.compile(r"^[A-Za-z0-9._\-]+(:[A-Za-z0-9._\-]+)*:\d+$")    # a:b:c:<numeric id>


def load_config(conf_path):
    values = {}
    with open(conf_path, encoding="utf-8") as config_file:
        for raw in config_file:
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            line = re.sub(r"^export\s+", "", line)
            if "=" not in line:
                continue
            key, value = line.split("=", 1)
            values[key.strip()] = value.strip().strip("\"'")
    return values


class ApiError(Exception):
    pass


def snippet(b, n=300):
    s = b.decode("utf-8", "replace") if isinstance(b, bytes) else str(b)
    return " ".join(s.split())[:n]


def get(url, debug=False, timeout=60, connect_timeout=10, retries=3):
    if debug:
        print(f"  GET {url}", file=sys.stderr)
    attempts = retries + 1
    for attempt in range(attempts):
        try:
            with urllib.request.urlopen(
                urllib.request.Request(url, headers=HEADERS),
                timeout=timeout,
            ) as r:
                body = r.read()
                if debug:
                    print(f"  -> {r.status}, {len(body)} bytes", file=sys.stderr)
            break
        except urllib.error.HTTPError as e:
            status = e.code
            response_body = e.read()
            if 500 <= status <= 599 and attempt < retries:
                time.sleep(2 ** attempt)
                continue
            raise ApiError(f"HTTP {status} for {url} :: {snippet(response_body)}")
        except urllib.error.URLError as e:
            reason = str(e.reason)
            timed_out = isinstance(e.reason, TimeoutError) or "timed out" in reason.lower()
            if timed_out and attempt < retries:
                time.sleep(2 ** attempt)
                continue
            raise ApiError(f"cannot reach {url} :: {e.reason}")
    else:
        raise ApiError(f"cannot reach {url}")
    try:
        return json.loads(body)
    except ValueError:
        raise ApiError(f"non-JSON response from {url} :: {snippet(body)}")


def resolve(keyword, debug, timeout=60, connect_timeout=10, retries=3):
    data = get(
        f"{BASE}/location?keyword={urllib.parse.quote(keyword)}",
        debug,
        timeout,
        connect_timeout,
        retries,
    )
    geo = data.get("GeoInfo") or {}
    slug, lid = geo.get("LocationSlug") or geo.get("Slug"), geo.get("LocationID")
    if not slug or not lid:
        raise ApiError(f"location response for {keyword!r} lacks LocationSlug/LocationID :: {snippet(json.dumps(data))}")
    return slug.strip("/").replace("/", ":"), str(lid)


def category_path(slug, location_id):
    path = slug.strip("/").replace("/", ":")
    if not path:
        raise ApiError("location response has an empty slug")
    if not path.rsplit(":", 1)[-1].isdigit():
        path += ":" + str(location_id)
    return path


def report_location_id_mismatch(data, expected_id, source, location):
    geo = data.get("GeoInfo") or {}
    payload_id = geo.get("LocationID")
    if payload_id is not None and str(payload_id) != str(expected_id):
        print(
            f"WARNING {location!r}: {source} LocationID {expected_id} differs from "
            f"payload GeoInfo.LocationID {payload_id}; payload saved unchanged",
            file=sys.stderr,
        )


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("locations")
    ap.add_argument("--out", default="scraped")
    ap.add_argument("--conf", default="conf/app.conf", help="config file for values missing from the environment")
    ap.add_argument("--delay", type=float, default=1.0, help="seconds between requests (be polite)")
    ap.add_argument("--timeout", type=float, default=60, help="response timeout in seconds")
    ap.add_argument("--connect-timeout", type=float, default=10, help="connection timeout in seconds")
    ap.add_argument("--retries", type=int, default=3, help="retry count for timeouts and HTTP 5xx responses")
    ap.add_argument("--debug", action="store_true", help="print every URL + status (never the API key)")
    a = ap.parse_args()
    config = load_config(a.conf) if os.path.isfile(a.conf) else {}
    global BASE, HEADERS
    BASE = os.environ.get("TRAVEL_API_URL") or config.get("TRAVEL_API_URL") or config.get("travelapiurl") or ""
    HEADERS = {
        "Accept": "application/json",
        "Origin": os.environ.get("TRAVEL_API_ORIGIN") or config.get("TRAVEL_API_ORIGIN") or config.get("travelapiorigin") or "",
        "X-Api-Key": os.environ.get("X_API_KEY") or config.get("X_API_KEY") or config.get("xapikey") or "",
    }
    BASE = BASE.rstrip("/")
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
                id_source = "direct slug"
            else:
                slug, location_id = resolve(kw, a.debug, a.timeout, a.connect_timeout, a.retries)
                path = category_path(slug, location_id)
                id_source = "resolver"
            time.sleep(a.delay)
            data = get(
                f"{BASE}/category/details/{path}?items=true",
                a.debug,
                a.timeout,
                a.connect_timeout,
                a.retries,
            )
            report_location_id_mismatch(data, location_id, id_source, kw)
            n = len(data.get("Result", {}).get("Items", []))
            fn = os.path.join(a.out, f"{location_id}.json")
            with open(fn, "w", encoding="utf-8") as output:
                json.dump(data, output, ensure_ascii=False, indent=1)
            print(f"ok   {kw!r:40} -> {path} [LocationID {location_id}]  ({n} items) -> {fn}")
        except ApiError as e:
            failed += 1
            print(f"FAIL {kw!r}: {e}", file=sys.stderr)
        time.sleep(a.delay)
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()