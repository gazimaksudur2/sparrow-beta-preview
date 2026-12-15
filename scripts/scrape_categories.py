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


class LocationSlugMissing(ApiError):
    def __init__(self, location_id):
        self.location_id = str(location_id)
        super().__init__("resolver returned LocationID without a category slug")


def snippet(b, n=300):
    s = b.decode("utf-8", "replace") if isinstance(b, bytes) else str(b)
    return " ".join(s.split())[:n]


def redacted_url(url):
    parts = urllib.parse.urlsplit(url)
    if not parts.netloc:
        return url
    return urllib.parse.urlunsplit((parts.scheme, "[upstream]", parts.path, parts.query, ""))


def get(url, debug=False, timeout=60, connect_timeout=10, retries=3):
    if debug:
        print(f"  GET {redacted_url(url)}", file=sys.stderr)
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
            raise ApiError(f"HTTP {status} for {redacted_url(url)} :: {snippet(response_body)}")
        except urllib.error.URLError as e:
            reason = str(e.reason)
            timed_out = isinstance(e.reason, TimeoutError) or "timed out" in reason.lower()
            if timed_out and attempt < retries:
                time.sleep(2 ** attempt)
                continue
            raise ApiError(f"cannot reach {redacted_url(url)} :: {e.reason}")
    else:
        raise ApiError(f"cannot reach {url}")
    try:
        return json.loads(body)
    except ValueError:
        raise ApiError(f"non-JSON response from {redacted_url(url)} :: {snippet(body)}")


def resolve(keyword, debug, timeout=60, connect_timeout=10, retries=3):
    data = get(
        f"{BASE}/location?keyword={urllib.parse.quote(keyword)}",
        debug,
        timeout,
        connect_timeout,
        retries,
    )
    geo = data.get("GeoInfo") or {}
    slug = data.get("Slug") or geo.get("LocationSlug") or geo.get("Slug")
    lid = geo.get("LocationID")
    if not lid:
        raise ApiError(f"location response for {keyword!r} lacks LocationSlug/LocationID :: {snippet(json.dumps(data))}")
    if not slug:
        raise LocationSlugMissing(lid)
    return slug.strip("/").replace("/", ":"), str(lid)


def category_path(slug):
    path = slug.strip("/").replace("/", ":")
    if not path:
        raise ApiError("location response has an empty slug")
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


def existing_payload(path):
    try:
        with open(path, encoding="utf-8") as payload_file:
            data = json.load(payload_file)
    except (OSError, ValueError):
        return None
    result = data.get("Result") if isinstance(data, dict) else None
    if not isinstance(result, dict) or not isinstance(result.get("Items"), list):
        return None
    return data


def safe_error(error):
    message = str(error)
    key = HEADERS.get("X-Api-Key", "")
    if key:
        message = message.replace(key, "[redacted]")
    return re.sub(r"https?://[^/\s]+", "[upstream]", message)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("locations")
    ap.add_argument("--out", default="scraped")
    ap.add_argument("--conf", default="conf/app.conf", help="config file for values missing from the environment")
    ap.add_argument("--delay", type=float, default=1.0, help="seconds between requests (be polite)")
    ap.add_argument("--timeout", type=float, default=60, help="response timeout in seconds")
    ap.add_argument("--connect-timeout", type=float, default=10, help="connection timeout in seconds")
    ap.add_argument("--retries", type=int, default=3, help="retry count for timeouts and HTTP 5xx responses")
    ap.add_argument("--skip-existing", action="store_true", help="skip valid payload files that already exist")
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
    summary = []
    with open(a.locations, encoding="utf-8") as locations:
        for line in locations:
            kw = line.strip()
            if not kw or kw.startswith("#"):
                continue
            row = {
                "keyword": kw,
                "status": "failed",
                "resolver_id": "",
                "payload_id": "",
                "items": "",
                "count": "",
                "error": "",
            }
            try:
                if DIRECT.match(kw):
                    path = kw
                    location_id = kw.rsplit(":", 1)[1]
                    id_source = "direct slug"
                else:
                    slug, location_id = resolve(kw, a.debug, a.timeout, a.connect_timeout, a.retries)
                    path = category_path(slug)
                    id_source = "resolver"
                row["resolver_id"] = location_id
                fn = os.path.join(a.out, f"{location_id}.json")
                if a.skip_existing:
                    cached = existing_payload(fn)
                    if cached is not None:
                        geo = cached.get("GeoInfo") or {}
                        result = cached["Result"]
                        row.update(
                            status="skipped",
                            payload_id=str(geo.get("LocationID", "")),
                            items=len(result["Items"]),
                            count=result.get("Count", ""),
                        )
                        summary.append(row)
                        time.sleep(a.delay)
                        continue
                time.sleep(a.delay)
                data = get(
                    f"{BASE}/category/details/{path}?items=true",
                    a.debug,
                    a.timeout,
                    a.connect_timeout,
                    a.retries,
                )
                report_location_id_mismatch(data, location_id, id_source, kw)
                payload_id = (data.get("GeoInfo") or {}).get("LocationID")
                if payload_id is None:
                    raise ApiError(f"category response for {kw!r} lacks GeoInfo.LocationID")
                payload_id = str(payload_id)
                result = data.get("Result") or {}
                n = len(result.get("Items", []))
                fn = os.path.join(a.out, f"{payload_id}.json")
                with open(fn, "w", encoding="utf-8") as output:
                    json.dump(data, output, ensure_ascii=False, indent=1)
                row.update(
                    status="ok",
                    payload_id=payload_id,
                    items=n,
                    count=result.get("Count", ""),
                )
            except LocationSlugMissing as e:
                row.update(status="skipped", resolver_id=e.location_id, error=safe_error(e))
            except ApiError as e:
                row["error"] = safe_error(e)
            except (OSError, ValueError, TypeError) as e:
                row["error"] = safe_error(e)
            summary.append(row)
            time.sleep(a.delay)
    print("keyword | status | resolver ID | payload LocationID | items | Count | error")
    for row in summary:
        print(" | ".join(str(row[key]) for key in (
            "keyword", "status", "resolver_id", "payload_id", "items", "count", "error"
        )))
    sys.exit(1 if any(row["status"] == "failed" for row in summary) else 0)


if __name__ == "__main__":
    main()