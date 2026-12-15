#!/usr/bin/env python3
"""Load scraped category-API responses into the `app` schema (see schema.sql).

    pip install psycopg2-binary
    python load_category.py --dsn postgresql://user:pass@localhost/demo CategoryWithItems.json CategoryWithoutItems.json
    python load_category.py --dsn ... --offset 24 page2.json     # append a later page of the same category

Idempotent: re-running a file upserts everything. Offset 0 replaces the category's stored item list.
"""
import argparse, json, re, sys
import psycopg2
from psycopg2.extras import Json

FEED_NAMES = {"BC": "Booking.com"}          # extend as new feeds appear


def upsert_chain(cur, chain):
    """chain = Breadcrumbs list (root -> leaf). Creates missing locations, links parents."""
    parent = None
    for b in chain:
        t = b["Type"]
        cur.execute("INSERT INTO location_type(code) VALUES (%s) ON CONFLICT (code) DO NOTHING", (t,))
        cur.execute("""INSERT INTO location(location_id, type_id, parent_id, slug, name)
                       VALUES (%s,(SELECT type_id FROM location_type WHERE code=%s),%s,%s,%s)
                       ON CONFLICT (location_id) DO UPDATE
                         SET parent_id = EXCLUDED.parent_id, name = EXCLUDED.name, slug = EXCLUDED.slug""",
                    (int(b["LocationID"]), t, parent, b["Slug"], b["Name"]))
        parent = int(b["LocationID"])


def lookup_id(cur, table, col_id, col_name, name, explicit_id=None):
    if explicit_id is not None:
        cur.execute(f"INSERT INTO {table}({col_id},{col_name}) VALUES (%s,%s) ON CONFLICT ({col_id}) DO NOTHING",
                    (int(explicit_id), name))
        return int(explicit_id)
    cur.execute(f"""INSERT INTO {table}({col_name}) VALUES (%s)
                    ON CONFLICT ({col_name}) DO UPDATE SET {col_name}=EXCLUDED.{col_name} RETURNING {col_id}""", (name,))
    return cur.fetchone()[0]


def load_category_geo(cur, g):
    upsert_chain(cur, g["Breadcrumbs"])
    loc_id = int(g["LocationID"])
    if g.get("LocationType") and g.get("TypeLevel") is not None:     # real level, learned from the source
        cur.execute("UPDATE location_type SET type_level=%s WHERE code=%s", (g["TypeLevel"], g["LocationType"]))
    cur.execute("""UPDATE location SET display_name=%s, country_code=%s, lat=%s, lng=%s, radius_km=%s,
                   ancestor_ids=%s, slug_list=%s, neighborhood=%s, google_place_id=%s, hg_location_id=%s,
                   trip_location_id=%s, is_sonder_type=%s, breadcrumbs=%s, city_name=%s, short_name=%s, country_name=%s,
                   state_name=%s, extra=%s WHERE location_id=%s""",
                (g.get("Name"), g.get("CountryCode"), g.get("Lat"), g.get("Lng"), g.get("RadiusInKm"),
                 [int(a) for a in g.get("Ancestors", [])] or None,
                 Json(g["SlugList"]) if g.get("SlugList") else None, Json(g["Neighborhood"]) if "Neighborhood" in g else None,
                 g.get("GooglePlaceId"), g.get("HgLocationId"), g.get("TripLocationId"),
                 g.get("IsSonderType"), Json(g.get("Breadcrumbs")), g.get("City"), g.get("ShortName"), g.get("Country"),
                 g.get("State"), Json({**leftover(g, "GeoInfo"), **explicit_nulls(g, ("City", "ShortName", "Country", "State"))}),
                 loc_id))
    return loc_id


def ensure_highlight(cur, name, source_id):
    """The source gives an id only for the primary highlight; other names get a generated id (>= 1000)."""
    cur.execute("SELECT highlight_id FROM highlight WHERE name=%s", (name,))
    row = cur.fetchone()
    if row:
        if source_id is not None and row[0] != int(source_id) and row[0] >= 1000:
            # the name was first seen without an id (generated); now the real source id is known -> re-key
            cur.execute("SELECT 1 FROM highlight WHERE highlight_id=%s", (int(source_id),))
            if cur.fetchone() is None:
                cur.execute("UPDATE highlight SET highlight_id=%s WHERE name=%s", (int(source_id), name))
                return int(source_id)
        return row[0]
    if source_id is not None:
        cur.execute("INSERT INTO highlight(highlight_id, name) OVERRIDING SYSTEM VALUE VALUES (%s,%s) "
                    "ON CONFLICT (highlight_id) DO UPDATE SET name=EXCLUDED.name RETURNING highlight_id",
                    (int(source_id), name))
    else:
        cur.execute("INSERT INTO highlight(name) VALUES (%s) RETURNING highlight_id", (name,))
    return cur.fetchone()[0]


def load_item(cur, it):
    g, p, pr = it["GeoInfo"], it["Property"], it["Partner"]
    upsert_chain(cur, g["Categories"])
    cur.execute("UPDATE location SET country_code = COALESCE(country_code, %s) WHERE location_id=%s",
                (g.get("CountryCode"), int(g["LocationID"])))
    code = it["ID"].split("-")[0]
    cur.execute("INSERT INTO feed(feed_id, code, name) VALUES (%s,%s,%s) ON CONFLICT (feed_id) DO NOTHING",
                (it["Feed"], code, FEED_NAMES.get(code, code)))
    lookup_id(cur, "property_type", "property_type_id", "name", p["PropertyType"], p["PropertyTypeCategoryId"])
    attr = lookup_id(cur, "property_attribute", "attribute_id", "name", p["PropertyAttribute"]) \
        if p.get("PropertyAttribute") else None
    c, b = p.get("Counts", {}), (lambda k: p.get(k))   # None = key absent; False stays False
    extra = {sec: v for sec, v in (("Item", leftover(it, "item")),
                                   ("GeoInfo", {**leftover(g, "item.GeoInfo"), **explicit_nulls(g, ("City", "Country"))}),
                                   ("Property", leftover(p, "Property")), ("Partner", leftover(pr, "Partner"))) if v}
    cur.execute("""
        INSERT INTO property(public_id, feed_id, partner_id, is_published, location_id, geo_display, categories, city, country, extra, lat, lng,
            name, slug, property_type_id, attribute_id, star_rating, review_score, review_count, bedrooms,
            bathrooms, max_occupancy, room_size, feature_image, is_ranked_image, price, cache_price,
            source_updated_at, image, review_scores, adult_only, eco_friendly, monthly_stays, pet_friendly, professionally_managed,
            stay_and_play, long_stay_friendly, work_friendly, partner_type, partner_url, partner_cache_url)
        VALUES (%(id)s,%(feed)s,%(pid)s,%(pub)s,%(loc)s,%(disp)s,%(cats)s,%(city)s,%(country)s,%(extra)s,%(lat)s,%(lng)s,%(name)s,%(slug)s,%(ptype)s,%(attr)s,
            %(star)s,%(score)s,%(rev)s,%(bed)s,%(bath)s,%(occ)s,%(size)s,%(img)s,%(rank_img)s,%(price)s,%(cprice)s,
            %(upd)s,%(image)s,%(rscores)s,%(adult)s,%(eco)s,%(month)s,%(pet)s,%(prof)s,%(snp)s,%(long)s,%(work)s,%(ptn)s,%(url)s,%(curl)s)
        ON CONFLICT (public_id) DO UPDATE SET
            is_published=EXCLUDED.is_published, location_id=EXCLUDED.location_id, geo_display=EXCLUDED.geo_display, categories=EXCLUDED.categories, city=EXCLUDED.city,
            country=EXCLUDED.country, extra=EXCLUDED.extra,
            lat=EXCLUDED.lat, lng=EXCLUDED.lng, name=EXCLUDED.name, slug=EXCLUDED.slug,
            property_type_id=EXCLUDED.property_type_id, attribute_id=EXCLUDED.attribute_id,
            star_rating=EXCLUDED.star_rating, review_score=EXCLUDED.review_score, review_count=EXCLUDED.review_count,
            bedrooms=EXCLUDED.bedrooms, bathrooms=EXCLUDED.bathrooms, max_occupancy=EXCLUDED.max_occupancy,
            room_size=EXCLUDED.room_size, feature_image=EXCLUDED.feature_image, is_ranked_image=EXCLUDED.is_ranked_image,
            price=EXCLUDED.price, cache_price=EXCLUDED.cache_price, source_updated_at=EXCLUDED.source_updated_at, image=EXCLUDED.image,
            review_scores=EXCLUDED.review_scores,
            adult_only=EXCLUDED.adult_only, eco_friendly=EXCLUDED.eco_friendly, monthly_stays=EXCLUDED.monthly_stays,
            pet_friendly=EXCLUDED.pet_friendly, professionally_managed=EXCLUDED.professionally_managed,
            stay_and_play=EXCLUDED.stay_and_play, long_stay_friendly=EXCLUDED.long_stay_friendly,
            work_friendly=EXCLUDED.work_friendly, partner_type=EXCLUDED.partner_type,
            partner_url=EXCLUDED.partner_url, partner_cache_url=EXCLUDED.partner_cache_url
        RETURNING property_id""",
        dict(id=it["ID"], feed=it["Feed"], pid=pr["ID"], pub=it.get("Published", True), loc=int(g["LocationID"]),
             disp=g.get("Display"), cats=Json(g.get("Categories")), city=g.get("City"), country=g.get("Country"), extra=Json(extra), lat=g.get("Lat"), lng=g.get("Lng"), name=p["PropertyName"],
             slug=p["PropertySlug"], ptype=int(p["PropertyTypeCategoryId"]), attr=attr, star=p.get("StarRating"),
             score=p.get("ReviewScore"), rev=c.get("Reviews"), bed=c.get("Bedroom"), bath=c.get("Bathroom"),
             occ=c.get("Occupancy"), size=p.get("RoomSize"), img=p.get("FeatureImage"),
             rank_img=p.get("IsRankedImage"), price=p.get("Price"), cprice=p.get("CachePrice"),
             upd=p.get("UpdatedAt"), image=Json(p.get("Image") or {}), rscores=Json(p.get("ReviewScores") or {}), adult=b("AdultOnly"), eco=b("EcoFriendly"), month=b("IsMonthlyStays"),
             pet=b("IsPetFriendly"), prof=b("IsProfessionallyManaged"), snp=b("IsStayAndPlay"),
             long=b("LongStayFriendlyHome"), work=b("WorkFriendlyHome"), ptn=pr.get("PropertyType"),
             url=pr.get("URL"), curl=pr.get("CacheURL")))
    pid = cur.fetchone()[0]

    cur.execute("DELETE FROM property_amenity WHERE property_id=%s", (pid,))
    top = {t["ID"]: n for n, t in enumerate(p.get("TopListedAmenities", []), 1)}
    for aid, name in p.get("Amenities", {}).items():
        lookup_id(cur, "amenity", "amenity_id", "name", name, aid)
        cur.execute("INSERT INTO property_amenity VALUES (%s,%s,%s)", (pid, int(aid), top.get(aid)))

    cur.execute("DELETE FROM property_highlight WHERE property_id=%s", (pid,))
    for pos, h in enumerate(p.get("PropertyHighlights", []), 1):
        primary = h == p.get("PropertyHighlight")
        hid = ensure_highlight(cur, h, p.get("PropertyHighlightID") if primary else None)
        cur.execute("INSERT INTO property_highlight(property_id, highlight_id, is_primary, position) "
                    "VALUES (%s,%s,%s,%s) ON CONFLICT DO NOTHING", (pid, hid, primary, pos))
    return pid


KNOWN = {  # every key the schema maps; anything else in a scraped file is reported, never silently lost
    "root": {"GeoInfo", "Result", "Sts", "IsRealTimeAvailabilityFound", "Success", "ShowFallbackData"},
    "GeoInfo": {"ActivityCountByDistances", "Breadcrumbs", "Center", "City", "Country", "CountryCode", "Display",
                "GooglePlaceId", "LocationID", "IsSonderType", "Lat", "Lng", "LocationSlug", "LocationType",
                "PropertyCount", "ShortName", "Name", "State", "PropertyCountByDistances", "RadiusInKm",
                "Neighborhood", "Ancestors", "TypeLevel", "HgLocationId", "TripLocationId", "SlugList"},
    "Result": {"Count", "UpdatedAt", "Items"},
    "item": {"ID", "Feed", "Published", "GeoInfo", "Property", "Partner"},
    "item.GeoInfo": {"Categories", "City", "Country", "CountryCode", "Display", "LocationID", "Lat", "Lng",
                     "DistanceFromCenter"},
    "Property": {"PropertyName", "PropertySlug", "PropertyType", "PropertyTypeCategoryId", "PropertyAttribute",
                 "StarRating", "ReviewScore", "RoomSize", "Counts", "Price", "CachePrice", "FeatureImage",
                 "IsRankedImage", "Image", "ReviewScores", "UpdatedAt", "AdultOnly", "EcoFriendly",
                 "IsMonthlyStays", "IsPetFriendly", "IsProfessionallyManaged", "IsStayAndPlay",
                 "LongStayFriendlyHome", "WorkFriendlyHome", "Amenities", "TopAmenities", "TopListedAmenities",
                 "PropertyHighlight", "PropertyHighlightID", "PropertyHighlights"},
    "Partner": {"ID", "URL", "CacheURL", "PropertyType"},
}


def explicit_nulls(obj, keys):
    """Keys that are present with value null in the source (column NULL can't tell 'absent' from 'null')."""
    return {k: None for k in keys if k in obj and obj[k] is None}


def leftover(obj, key):
    """Keys of obj that the schema has no column for; they are kept verbatim in `extra`."""
    return {k: v for k, v in obj.items() if k not in KNOWN[key]}


def warn_unknown(d, path):
    def chk(obj, key, where):
        extra = set(obj) - KNOWN[key]
        if extra:
            print(f"  WARNING {path} {where}: unmapped keys {sorted(extra)} (kept verbatim in `extra`)", file=sys.stderr)
    chk(d, "root", "root"); chk(d["GeoInfo"], "GeoInfo", "GeoInfo"); chk(d.get("Result", {}), "Result", "Result")
    for it in d.get("Result", {}).get("Items", []):
        chk(it, "item", it["ID"]); chk(it["GeoInfo"], "item.GeoInfo", it["ID"])
        chk(it["Property"], "Property", it["ID"]); chk(it["Partner"], "Partner", it["ID"])


def load_file(conn, path, offset):
    d = json.load(open(path))
    warn_unknown(d, path)
    with conn.cursor() as cur:
        cur.execute("SET search_path = app, public")
        loc_id = load_category_geo(cur, d["GeoInfo"])
        r, g = d.get("Result", {}), d["GeoInfo"]
        sts = d.get("Sts") or {}
        cur.execute("""INSERT INTO category_stats(location_id, result_count, property_count, property_count_by_km,
                           activity_count_by_km, result_updated_at, sts_route, all_feed_ratio,
                           is_realtime_availability_found, show_fallback_data, extra, scraped_at)
                       VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s, now())
                       ON CONFLICT (location_id) DO UPDATE SET result_count=EXCLUDED.result_count,
                           property_count=EXCLUDED.property_count, property_count_by_km=EXCLUDED.property_count_by_km,
                           activity_count_by_km=EXCLUDED.activity_count_by_km,
                           result_updated_at=EXCLUDED.result_updated_at, sts_route=EXCLUDED.sts_route,
                           all_feed_ratio=EXCLUDED.all_feed_ratio,
                           is_realtime_availability_found=EXCLUDED.is_realtime_availability_found,
                           show_fallback_data=EXCLUDED.show_fallback_data, extra=EXCLUDED.extra, scraped_at=now()""",
                    (loc_id, r.get("Count", 0), g.get("PropertyCount"),
                     Json(g["PropertyCountByDistances"]) if "PropertyCountByDistances" in g else None,
                     Json(g["ActivityCountByDistances"]) if "ActivityCountByDistances" in g else None,
                     r.get("UpdatedAt"), sts.get("StsRoute"),
                     Json(sts["AllFeedRatio"]) if "AllFeedRatio" in sts else None,
                     d.get("IsRealTimeAvailabilityFound"), d.get("ShowFallbackData"),
                     Json({k: v for k, v in (("Root", leftover(d, "root")), ("Result", leftover(r, "Result"))) if v})))
        items = r.get("Items", [])
        if offset == 0:
            cur.execute("DELETE FROM category_item WHERE location_id=%s", (loc_id,))
        for n, it in enumerate(items, offset + 1):
            pid = load_item(cur, it)
            km = float(re.match(r"[\d.]+", it["GeoInfo"].get("DistanceFromCenter", "") or "0").group())
            cur.execute("INSERT INTO category_item VALUES (%s,%s,%s,%s)", (loc_id, n, pid, km))
    conn.commit()
    print(f"{path}: location {loc_id}, {len(items)} items loaded at offset {offset}")


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--dsn", required=True)
    ap.add_argument("--offset", type=int, default=0, help="position offset when loading page 2+ of a category")
    ap.add_argument("files", nargs="+")
    a = ap.parse_args()
    conn = psycopg2.connect(a.dsn)
    try:
        for f in a.files:
            load_file(conn, f, a.offset)
    except Exception:
        conn.rollback(); raise