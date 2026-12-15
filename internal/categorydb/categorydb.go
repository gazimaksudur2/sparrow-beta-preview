// Package categorydb serves the "category details" response straight from PostgreSQL.
// All JSON shaping happens inside the database (app.category_details), so this layer
// validates the upstream slug, calls the function and returns the JSON bytes untouched.
package categorydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq" // any database/sql Postgres driver works (e.g. pgx's stdlib) - change this import only
)

const DefaultLimit = 24

var (
	ErrNotFound = errors.New("category not found")
	ErrBadSlug  = errors.New("invalid category slug")
)

type Store struct{ db *sql.DB }

// Open connects and verifies the connection. dsn example:
//
//	postgres://sparrow:sparrow@localhost:5432/sparrow?sslmode=disable
func Open(dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10) // 10-15 req/s of ~ms queries needs far less
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// ParseLocationSlug splits an upstream category slug such as
// "bangladesh:dhaka-division:dhaka:973" into its database path and location ID.
func ParseLocationSlug(slug string) (int64, string, error) {
	parts := strings.Split(slug, ":")
	if len(parts) < 2 {
		return 0, "", ErrBadSlug
	}
	for _, part := range parts {
		if part == "" || strings.IndexFunc(part, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-')
		}) >= 0 {
			return 0, "", ErrBadSlug
		}
	}
	id, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", ErrBadSlug
	}
	return id, strings.Join(parts[:len(parts)-1], "/"), nil
}

// Details returns the full response body for a colon-delimited upstream slug.
// The ID and slug path must both identify the same stored location.
// cursor is the previous page's Result.NextCursor (0 = first page).
// includeItems=false is the "no items" variant (GeoInfo + Result.Count only).
func (s *Store) Details(ctx context.Context, slug string, includeItems bool, cursor int) (json.RawMessage, error) {
	locationID, locationSlug, err := ParseLocationSlug(slug)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var raw []byte // jsonb NULL => nil
	err = s.db.QueryRowContext(ctx,
		`SELECT app.category_details($1, $2, $3, $4)
		   FROM app.location
		  WHERE location_id = $1 AND slug = $5`,
		locationID, includeItems, DefaultLimit, cursor, locationSlug).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, ErrNotFound
	}
	return json.RawMessage(raw), nil
}
