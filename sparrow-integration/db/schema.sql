-- =============================================================================
--  Category API demo schema  --  plain PostgreSQL 13+ (no extensions)
--  Data is SCRAPED from the real category API and served by your own API.
--  Category = a location node (country > state > city). A category page =
--  location facts + the ordered list of property cards the source returned.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS app;
SET search_path = app, public;

-- ---------------------------------------------------------------- reference --
CREATE TABLE location_type (
    type_id    smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       text     NOT NULL UNIQUE,        -- "LocationType" / breadcrumb "Type": country | state | city | ...
    type_level smallint                         -- "TypeLevel" (city = 4); NULL until a scraped category of that type reveals it
);

CREATE TABLE feed (
    feed_id smallint PRIMARY KEY,               -- "Feed": 11
    code    text NOT NULL UNIQUE,               -- 'BC' (prefix of 'BC-16612299')
    name    text NOT NULL
);

CREATE TABLE property_type (
    property_type_id smallint PRIMARY KEY,      -- "PropertyTypeCategoryId": 1 Apartment, 6 House
    name             text NOT NULL UNIQUE
);

CREATE TABLE property_attribute (               -- "PropertyAttribute": Family Friendly, ...
    attribute_id smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         text NOT NULL UNIQUE
);

CREATE TABLE highlight (                        -- "PropertyHighlight(s)": 3 Highly Rated, 5 Price Dropped
    highlight_id smallint PRIMARY KEY,
    name         text NOT NULL UNIQUE
);

CREATE TABLE amenity (
    amenity_id smallint PRIMARY KEY,
    name       text NOT NULL UNIQUE
);

-- ----------------------------------------------------------------- location --
CREATE TABLE location (
    location_id  bigint   PRIMARY KEY,          -- upstream LocationID, not generated
    type_id      smallint NOT NULL REFERENCES location_type,
    parent_id    bigint   REFERENCES location,  -- breadcrumb chain = walk parent_id
    slug         text     NOT NULL UNIQUE,      -- 'south-africa/northern-cape/kimberley'
    name         text     NOT NULL,
    display_name text,                          -- 'Kimberley, Northern Cape, South Africa'
    country_code char(2),
    lat          numeric(9,6),                  -- center (only filled for scraped categories)
    lng          numeric(9,6),
    radius_km    numeric(8,2),
    ancestor_ids bigint[],                      -- verbatim "Ancestors" (contains ids we have no row for)
    slug_list    jsonb,                         -- verbatim "SlugList" {"en": "...", "es": "..."}
    neighborhood jsonb NOT NULL DEFAULT '{}',   -- verbatim "Neighborhood"
    -- scalar fields exactly as scraped for the category (NULL for ancestor-only rows)
    breadcrumbs  jsonb,                         -- verbatim "Breadcrumbs" of the scraped category
    city_name    text,                          -- "City"
    short_name   text,                          -- "ShortName"
    country_name text,                          -- "Country"
    state_name   text,                          -- "State"
    extra        jsonb NOT NULL DEFAULT '{}',   -- any other GeoInfo keys the source sends, verbatim
    -- every id the source exposes for a location (NULL when the scraped response did not carry it)
    google_place_id  text,                      -- "GooglePlaceId"
    hg_location_id   text,                      -- "HgLocationId"
    trip_location_id text,                      -- "TripLocationId"
    is_sonder_type boolean NOT NULL DEFAULT false
);
CREATE INDEX location_parent_idx ON location (parent_id);

-- One row per scraped category: counters exactly as the source reported them.
CREATE TABLE category_stats (
    location_id            bigint PRIMARY KEY REFERENCES location ON DELETE CASCADE,
    result_count           integer NOT NULL DEFAULT 0,   -- "Result.Count" (can exceed stored items)
    property_count         integer NOT NULL DEFAULT 0,   -- "GeoInfo.PropertyCount"
    property_count_by_km   jsonb   NOT NULL DEFAULT '{}',-- {"5km":39,"10km":0,...}
    activity_count_by_km   jsonb   NOT NULL DEFAULT '{}',
    result_updated_at      timestamptz,                  -- "Result.UpdatedAt"
    sts_route              text,                         -- "Sts.StsRoute"   'ROW->default->desktop'
    all_feed_ratio         jsonb,                        -- "Sts.AllFeedRatio" {"11": 100}
    is_realtime_availability_found boolean NOT NULL DEFAULT false,  -- root flag
    show_fallback_data     boolean NOT NULL DEFAULT false,          -- root flag
    extra                  jsonb   NOT NULL DEFAULT '{}',   -- unmodelled keys: {"Root": {...}, "Result": {...}}
    scraped_at             timestamptz NOT NULL DEFAULT now()
);

-- ----------------------------------------------------------------- property --
CREATE TABLE property (
    property_id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id        text     NOT NULL UNIQUE,  -- "ID": 'BC-16612299'
    feed_id          smallint NOT NULL REFERENCES feed,
    partner_id       text     NOT NULL,         -- Partner.ID
    is_published     boolean  NOT NULL DEFAULT true,
    location_id      bigint   NOT NULL REFERENCES location,
    geo_display      text,                      -- item GeoInfo.Display (source varies per item)
    categories       jsonb,                     -- verbatim item GeoInfo.Categories (the item's own breadcrumb chain)
    city             text,                      -- item GeoInfo.City    (stored as scraped: breadcrumbs can hold several cities)
    country          text,                      -- item GeoInfo.Country
    extra            jsonb NOT NULL DEFAULT '{}',  -- unmodelled keys by section: {"Item":{},"GeoInfo":{},"Property":{},"Partner":{}}
    lat              numeric(9,6),
    lng              numeric(9,6),

    name             text NOT NULL,
    slug             text NOT NULL,
    property_type_id smallint NOT NULL REFERENCES property_type,
    attribute_id     smallint REFERENCES property_attribute,
    star_rating      smallint,
    review_score     numeric(4,2),
    review_count     integer,
    bedrooms         smallint,
    bathrooms        smallint,
    max_occupancy    smallint,
    room_size        numeric(10,2),
    feature_image    text,
    is_ranked_image  boolean,
    image            jsonb NOT NULL DEFAULT '{}',   -- verbatim "Image"        (empty in samples, structure unknown)
    review_scores    jsonb NOT NULL DEFAULT '{}',   -- verbatim "ReviewScores" (empty in samples, structure unknown)
    price            numeric(12,2),             -- USD
    cache_price      numeric(12,2),             -- USD
    source_updated_at timestamptz,              -- Property.UpdatedAt

    adult_only             boolean NOT NULL DEFAULT false,
    eco_friendly           boolean NOT NULL DEFAULT false,
    monthly_stays          boolean NOT NULL DEFAULT false,
    pet_friendly           boolean NOT NULL DEFAULT false,
    professionally_managed boolean NOT NULL DEFAULT false,
    stay_and_play          boolean NOT NULL DEFAULT false,
    long_stay_friendly     boolean NOT NULL DEFAULT false,
    work_friendly          boolean NOT NULL DEFAULT false,

    partner_type     text,                      -- Partner.PropertyType ('Guest Houses')
    partner_url      text,                      -- Partner.URL
    partner_cache_url text                      -- Partner.CacheURL
);

CREATE TABLE property_amenity (
    property_id bigint   NOT NULL REFERENCES property ON DELETE CASCADE,
    amenity_id  smallint NOT NULL REFERENCES amenity,
    top_rank    smallint,                       -- 1..n => in TopAmenities / TopListedAmenities
    PRIMARY KEY (property_id, amenity_id)
);

CREATE TABLE property_highlight (
    property_id  bigint   NOT NULL REFERENCES property ON DELETE CASCADE,
    highlight_id smallint NOT NULL REFERENCES highlight,
    is_primary   boolean  NOT NULL DEFAULT false,  -- "PropertyHighlight" (single) vs list
    PRIMARY KEY (property_id, highlight_id)
);

-- ------------------------------------------------------------ category list --
-- The ordered list a category returned. PK doubles as THE read index:
-- keyset pagination = WHERE location_id = :l AND position > :cursor ORDER BY position LIMIT :n
CREATE TABLE category_item (
    location_id bigint   NOT NULL REFERENCES location ON DELETE CASCADE,
    position    integer  NOT NULL,              -- 1-based order in the source response
    property_id bigint   NOT NULL REFERENCES property ON DELETE CASCADE,
    distance_km numeric(6,2),                   -- "DistanceFromCenter" to THIS category's center
    PRIMARY KEY (location_id, position),
    UNIQUE (location_id, property_id)
);

-- ===================================================================== reads ==
CREATE OR REPLACE FUNCTION breadcrumbs(p_location_id bigint) RETURNS jsonb
LANGUAGE sql STABLE SET search_path = app, public AS $$
  WITH RECURSIVE chain AS (
      SELECT l.*, 1 AS depth FROM location l WHERE l.location_id = p_location_id
      UNION ALL
      SELECT p.*, c.depth + 1 FROM location p JOIN chain c ON p.location_id = c.parent_id
  )
  SELECT COALESCE(jsonb_agg(jsonb_build_object(
           'Name', c.name, 'Slug', c.slug, 'Type', t.code,
           'Display', to_jsonb(string_to_array(c.slug, '/')),
           'LocationID', c.location_id::text) ORDER BY c.depth DESC), '[]')
    FROM chain c JOIN location_type t USING (type_id)
$$;

-- Name of the DEEPEST breadcrumb of a type (a chain may contain several 'city' entries); NULL if none.
CREATE OR REPLACE FUNCTION crumb_name(p_crumbs jsonb, p_type text) RETURNS text
LANGUAGE sql IMMUTABLE AS $$
  SELECT t.j->>'Name' FROM jsonb_array_elements(p_crumbs) WITH ORDINALITY AS t(j, n)
   WHERE t.j->>'Type' = p_type ORDER BY t.n DESC LIMIT 1
$$;

CREATE OR REPLACE FUNCTION category_items(p_location_id bigint, p_limit int DEFAULT 24,
                                          p_after_position int DEFAULT 0)
RETURNS TABLE ("position" int, item jsonb) LANGUAGE sql STABLE SET search_path = app, public AS $$
  SELECT ci.position,
    jsonb_build_object(
      'ID', p.public_id, 'Feed', p.feed_id, 'Published', p.is_published,
      'GeoInfo', jsonb_build_object(
         'Categories', COALESCE(p.categories, bc.b),
         'City',    COALESCE(p.city,    crumb_name(bc.b, 'city')),
         'Country', COALESCE(p.country, crumb_name(bc.b, 'country')),
         'CountryCode', loc.country_code, 'Display', p.geo_display, 'LocationID', p.location_id::text,
         'Lat', trim_scale(p.lat)::text, 'Lng', trim_scale(p.lng)::text,
         'DistanceFromCenter', to_char(ci.distance_km, 'FM990.00') || ' km')
         || COALESCE(p.extra->'GeoInfo', '{}'),
      'Property', jsonb_strip_nulls(jsonb_build_object(
         'PropertyName', p.name, 'PropertySlug', p.slug, 'PropertyType', pt.name,
         'PropertyTypeCategoryId', p.property_type_id::text, 'PropertyAttribute', pa.name,
         'StarRating', p.star_rating, 'ReviewScore', p.review_score, 'RoomSize', p.room_size,
         'Counts', jsonb_build_object('Bedroom', p.bedrooms, 'Bathroom', p.bathrooms,
                                      'Reviews', p.review_count, 'Occupancy', p.max_occupancy),
         'Price', p.price, 'CachePrice', p.cache_price,
         'FeatureImage', p.feature_image, 'IsRankedImage', p.is_ranked_image,
         'UpdatedAt', p.source_updated_at,
         'AdultOnly', NULLIF(p.adult_only, false), 'EcoFriendly', NULLIF(p.eco_friendly, false),
         'IsMonthlyStays', NULLIF(p.monthly_stays, false), 'IsPetFriendly', NULLIF(p.pet_friendly, false),
         'IsProfessionallyManaged', NULLIF(p.professionally_managed, false),
         'IsStayAndPlay', NULLIF(p.stay_and_play, false),
         'LongStayFriendlyHome', NULLIF(p.long_stay_friendly, false),
         'WorkFriendlyHome', NULLIF(p.work_friendly, false),
         'Amenities', (SELECT jsonb_object_agg(a.amenity_id::text, a.name)
                         FROM property_amenity x JOIN amenity a USING (amenity_id) WHERE x.property_id = p.property_id),
         'TopAmenities', (SELECT jsonb_agg(a.name ORDER BY x.top_rank)
                         FROM property_amenity x JOIN amenity a USING (amenity_id)
                        WHERE x.property_id = p.property_id AND x.top_rank IS NOT NULL),
         'TopListedAmenities', (SELECT jsonb_agg(jsonb_build_object('ID', a.amenity_id::text, 'Name', a.name) ORDER BY x.top_rank)
                         FROM property_amenity x JOIN amenity a USING (amenity_id)
                        WHERE x.property_id = p.property_id AND x.top_rank IS NOT NULL),
         'PropertyHighlight',   (SELECT h.name FROM property_highlight x JOIN highlight h USING (highlight_id)
                                  WHERE x.property_id = p.property_id AND x.is_primary),
         'PropertyHighlightID', (SELECT h.highlight_id::text FROM property_highlight x JOIN highlight h USING (highlight_id)
                                  WHERE x.property_id = p.property_id AND x.is_primary),
         'PropertyHighlights',  (SELECT jsonb_agg(h.name) FROM property_highlight x JOIN highlight h USING (highlight_id)
                                  WHERE x.property_id = p.property_id)))
                  || jsonb_build_object('Image', p.image, 'ReviewScores', p.review_scores)
                  || COALESCE(p.extra->'Property', '{}'),
      'Partner', jsonb_build_object('ID', p.partner_id, 'URL', p.partner_url,
                                    'CacheURL', p.partner_cache_url, 'PropertyType', p.partner_type)
                 || COALESCE(p.extra->'Partner', '{}'))
    || COALESCE(p.extra->'Item', '{}')
  FROM category_item ci
  JOIN property p       ON p.property_id = ci.property_id
  JOIN location loc     ON loc.location_id = p.location_id
  JOIN property_type pt ON pt.property_type_id = p.property_type_id
  CROSS JOIN LATERAL (SELECT breadcrumbs(p.location_id) AS b) bc
  LEFT JOIN property_attribute pa ON pa.attribute_id = p.attribute_id
  WHERE ci.location_id = p_location_id AND ci.position > p_after_position
  ORDER BY ci.position
  LIMIT p_limit
$$;

-- Whole response. p_include_items = false  ==  "?items=0".  NULL result => 404.
CREATE OR REPLACE FUNCTION category_details(p_location_id bigint, p_include_items boolean DEFAULT true,
                                            p_limit int DEFAULT 24, p_after_position int DEFAULT 0)
RETURNS jsonb LANGUAGE plpgsql STABLE SET search_path = app, public AS $$
DECLARE v_geo jsonb; v_stats category_stats; v_items jsonb; v_last int; v_tail jsonb;
BEGIN
  SELECT * INTO v_stats FROM category_stats WHERE location_id = p_location_id;
  IF NOT FOUND THEN RETURN NULL; END IF;

  SELECT jsonb_strip_nulls(jsonb_build_object(
      'Center', CASE WHEN l.lng IS NULL THEN '{}'::jsonb
                     ELSE jsonb_build_object('Type', 'Point', 'Coordinates', jsonb_build_array(l.lng, l.lat)) END,
      'City', COALESCE(l.city_name, l.name), 'ShortName', COALESCE(l.short_name, l.name),
      'Name', l.display_name, 'CountryCode', l.country_code,
      'Country', COALESCE(l.country_name, crumb_name(breadcrumbs(l.location_id), 'country')),
      'State',   COALESCE(l.state_name,   crumb_name(breadcrumbs(l.location_id), 'state')),
      'Neighborhood', l.neighborhood,
      'Display', to_jsonb(string_to_array(l.slug, '/')),
      'LocationID', l.location_id::text, 'LocationSlug', l.slug, 'LocationType', t.code, 'TypeLevel', t.type_level,
      'Lat', trim_scale(l.lat)::text, 'Lng', trim_scale(l.lng)::text, 'RadiusInKm', l.radius_km, 'IsSonderType', l.is_sonder_type,
      'Ancestors', to_jsonb(l.ancestor_ids::text[]), 'SlugList', l.slug_list,
      'GooglePlaceId', l.google_place_id, 'HgLocationId', l.hg_location_id, 'TripLocationId', l.trip_location_id,
      'PropertyCount', v_stats.property_count,
      'PropertyCountByDistances', v_stats.property_count_by_km,
      'ActivityCountByDistances', v_stats.activity_count_by_km))
      || jsonb_build_object('Breadcrumbs', COALESCE(l.breadcrumbs, breadcrumbs(l.location_id)))
      || COALESCE(l.extra, '{}')
    INTO v_geo
    FROM location l JOIN location_type t USING (type_id) WHERE l.location_id = p_location_id;

  v_tail := jsonb_build_object('Success', true,
              'IsRealTimeAvailabilityFound', v_stats.is_realtime_availability_found,
              'ShowFallbackData', v_stats.show_fallback_data)
         || COALESCE(v_stats.extra->'Root', '{}')
         || CASE WHEN v_stats.sts_route IS NULL THEN '{}'::jsonb
                 ELSE jsonb_build_object('Sts', jsonb_build_object('StsRoute', v_stats.sts_route,
                                                                    'AllFeedRatio', v_stats.all_feed_ratio)) END;

  IF NOT p_include_items OR v_stats.result_count = 0 THEN
    RETURN jsonb_build_object('GeoInfo', v_geo, 'Result', jsonb_build_object('Count', v_stats.result_count) || COALESCE(v_stats.extra->'Result', '{}')) || v_tail;
  END IF;

  SELECT jsonb_agg(item ORDER BY "position"), MAX("position") INTO v_items, v_last
    FROM category_items(p_location_id, p_limit, p_after_position);

  RETURN jsonb_build_object('GeoInfo', v_geo,
      'Result', jsonb_strip_nulls(jsonb_build_object(
          'Count', v_stats.result_count, 'UpdatedAt', v_stats.result_updated_at,
          'NextCursor', CASE WHEN v_last IS NOT NULL AND EXISTS (
              SELECT 1 FROM category_item WHERE location_id = p_location_id AND position > v_last)
              THEN v_last END))
          || jsonb_build_object('Items', COALESCE(v_items, '[]'))     -- outside strip_nulls: keep nulls inside items
          || COALESCE(v_stats.extra->'Result', '{}')) || v_tail;
END $$;
