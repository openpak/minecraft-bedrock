// Package store persists Minecraft Bedrock Screenshot Gallery metadata and
// Realms metadata in PostgreSQL (schema bedrock), with an in-memory fallback
// for tests. No player identity columns are stored (account_id / xuid only).
package store

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GalleryItem is one screenshot stored in the Screenshot Gallery.
type GalleryItem struct {
	ID        string    `json:"id"`
	AccountID string    `json:"-"`
	XUID      string    `json:"xuid"`
	Title     string    `json:"title,omitempty"`
	Mime      string    `json:"mimeType"`
	SizeBytes int64     `json:"sizeBytes"`
	Featured  bool      `json:"isFeatured"`
	CreatedAt time.Time `json:"captureTime"`
}

// Realm is a hosted Bedrock Realm entry.
type Realm struct {
	ID             int64     `json:"id"`
	OwnerAccountID string    `json:"-"`
	OwnerXUID      string    `json:"ownerUUID"`
	Name           string    `json:"name"`
	MOTD           string    `json:"motd"`
	State          string    `json:"state"`
	MaxPlayers     int       `json:"maxPlayers"`
	HostAddr       string    `json:"-"`
	HostPort       int       `json:"-"`
	CreatedAt      time.Time `json:"-"`
}

// RealmStory is a Realms Stories timeline post.
type RealmStory struct {
	ID        string    `json:"id"`
	RealmID   int64     `json:"realmId"`
	AccountID string    `json:"-"`
	XUID      string    `json:"xuid"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"timePosted"`
}

// Store wraps either Postgres or an in-memory map.
type Store struct {
	pool *pgxpool.Pool

	mu      sync.RWMutex
	gallery map[string]GalleryItem
	realms  map[int64]Realm
	stories map[string]RealmStory
	nextRID int64
}

const schemaSQL = `
CREATE SCHEMA IF NOT EXISTS bedrock;

CREATE TABLE IF NOT EXISTS bedrock.gallery_items (
	id TEXT PRIMARY KEY,
	account_id TEXT NOT NULL,
	xuid TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	mime TEXT NOT NULL DEFAULT 'image/jpeg',
	size_bytes BIGINT NOT NULL DEFAULT 0,
	featured BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_bedrock_gallery_account ON bedrock.gallery_items (account_id);
CREATE INDEX IF NOT EXISTS idx_bedrock_gallery_xuid ON bedrock.gallery_items (xuid);

CREATE TABLE IF NOT EXISTS bedrock.realms (
	id BIGSERIAL PRIMARY KEY,
	owner_account_id TEXT NOT NULL,
	owner_xuid TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	motd TEXT NOT NULL DEFAULT '',
	state TEXT NOT NULL DEFAULT 'OPEN',
	max_players INT NOT NULL DEFAULT 10,
	host_addr TEXT NOT NULL DEFAULT '',
	host_port INT NOT NULL DEFAULT 19132,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_bedrock_realms_owner ON bedrock.realms (owner_account_id);

CREATE TABLE IF NOT EXISTS bedrock.realm_stories (
	id TEXT PRIMARY KEY,
	realm_id BIGINT NOT NULL REFERENCES bedrock.realms(id) ON DELETE CASCADE,
	account_id TEXT NOT NULL,
	xuid TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_bedrock_stories_realm ON bedrock.realm_stories (realm_id);
CREATE INDEX IF NOT EXISTS idx_bedrock_stories_account ON bedrock.realm_stories (account_id);
`

// Open connects to Postgres when dsn != "", else starts in-memory.
func Open(ctx context.Context, dsn string) (*Store, error) {
	s := &Store{
		gallery: make(map[string]GalleryItem),
		realms:  make(map[int64]Realm),
		stories: make(map[string]RealmStory),
		nextRID: 1000,
	}
	if strings.TrimSpace(dsn) == "" {
		return s, nil
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		pool.Close()
		return nil, err
	}
	s.pool = pool
	return s, nil
}

// Close closes the Postgres pool if open.
func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// PutGallery inserts or replaces a gallery item.
func (s *Store) PutGallery(ctx context.Context, it GalleryItem) error {
	if s.pool != nil {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO bedrock.gallery_items (id, account_id, xuid, title, mime, size_bytes, featured, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (id) DO UPDATE SET title=EXCLUDED.title, mime=EXCLUDED.mime, size_bytes=EXCLUDED.size_bytes, featured=EXCLUDED.featured`,
			it.ID, it.AccountID, it.XUID, it.Title, it.Mime, it.SizeBytes, it.Featured, it.CreatedAt)
		return err
	}
	s.mu.Lock()
	s.gallery[it.ID] = it
	s.mu.Unlock()
	return nil
}

// GetGallery fetches one gallery item by ID.
func (s *Store) GetGallery(ctx context.Context, id string) (GalleryItem, bool, error) {
	if s.pool != nil {
		var it GalleryItem
		err := s.pool.QueryRow(ctx, `
			SELECT id, account_id, xuid, title, mime, size_bytes, featured, created_at
			FROM bedrock.gallery_items WHERE id=$1`, id).
			Scan(&it.ID, &it.AccountID, &it.XUID, &it.Title, &it.Mime, &it.SizeBytes, &it.Featured, &it.CreatedAt)
		if err != nil {
			if strings.Contains(err.Error(), "no rows") {
				return GalleryItem{}, false, nil
			}
			return GalleryItem{}, false, err
		}
		return it, true, nil
	}
	s.mu.RLock()
	it, ok := s.gallery[id]
	s.mu.RUnlock()
	return it, ok, nil
}

// ListGallery returns gallery items filtered by xuid (optional) and featuredOnly.
func (s *Store) ListGallery(ctx context.Context, xuid string, featuredOnly bool) ([]GalleryItem, error) {
	if s.pool != nil {
		rows, err := s.pool.Query(ctx, `
			SELECT id, account_id, xuid, title, mime, size_bytes, featured, created_at
			FROM bedrock.gallery_items
			WHERE ($1 = '' OR xuid = $1) AND (NOT $2 OR featured = TRUE)
			ORDER BY created_at DESC LIMIT 200`, xuid, featuredOnly)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []GalleryItem{}
		for rows.Next() {
			var it GalleryItem
			if err := rows.Scan(&it.ID, &it.AccountID, &it.XUID, &it.Title, &it.Mime, &it.SizeBytes, &it.Featured, &it.CreatedAt); err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}
	s.mu.RLock()
	out := []GalleryItem{}
	for _, it := range s.gallery {
		if xuid != "" && it.XUID != xuid {
			continue
		}
		if featuredOnly && !it.Featured {
			continue
		}
		out = append(out, it)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// DeleteGallery deletes a gallery item owned by accountID.
func (s *Store) DeleteGallery(ctx context.Context, id, accountID string) (bool, error) {
	if s.pool != nil {
		tag, err := s.pool.Exec(ctx, `DELETE FROM bedrock.gallery_items WHERE id=$1 AND account_id=$2`, id, accountID)
		return tag.RowsAffected() > 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.gallery[id]; ok && it.AccountID == accountID {
		delete(s.gallery, id)
		return true, nil
	}
	return false, nil
}

// SetFeatured toggles featured status on a gallery item owned by accountID.
func (s *Store) SetFeatured(ctx context.Context, id, accountID string, featured bool) (bool, error) {
	if s.pool != nil {
		tag, err := s.pool.Exec(ctx, `UPDATE bedrock.gallery_items SET featured=$1 WHERE id=$2 AND account_id=$3`, featured, id, accountID)
		return tag.RowsAffected() > 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.gallery[id]; ok && it.AccountID == accountID {
		it.Featured = featured
		s.gallery[id] = it
		return true, nil
	}
	return false, nil
}

// ListRealms returns all realms (optionally filtered to owner).
func (s *Store) ListRealms(ctx context.Context) ([]Realm, error) {
	if s.pool != nil {
		rows, err := s.pool.Query(ctx, `
			SELECT id, owner_account_id, owner_xuid, name, motd, state, max_players, host_addr, host_port, created_at
			FROM bedrock.realms ORDER BY id ASC LIMIT 50`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Realm{}
		for rows.Next() {
			var r Realm
			if err := rows.Scan(&r.ID, &r.OwnerAccountID, &r.OwnerXUID, &r.Name, &r.MOTD, &r.State, &r.MaxPlayers, &r.HostAddr, &r.HostPort, &r.CreatedAt); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}
	s.mu.RLock()
	out := make([]Realm, 0, len(s.realms))
	for _, r := range s.realms {
		out = append(out, r)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// CreateRealm adds a realm row.
func (s *Store) CreateRealm(ctx context.Context, r Realm) (Realm, error) {
	if r.State == "" {
		r.State = "OPEN"
	}
	if r.MaxPlayers <= 0 {
		r.MaxPlayers = 10
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	if s.pool != nil {
		err := s.pool.QueryRow(ctx, `
			INSERT INTO bedrock.realms (owner_account_id, owner_xuid, name, motd, state, max_players, host_addr, host_port, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			r.OwnerAccountID, r.OwnerXUID, r.Name, r.MOTD, r.State, r.MaxPlayers, r.HostAddr, r.HostPort, r.CreatedAt).Scan(&r.ID)
		return r, err
	}
	s.mu.Lock()
	s.nextRID++
	r.ID = s.nextRID
	s.realms[r.ID] = r
	s.mu.Unlock()
	return r, nil
}

// ListStories returns stories for a realm.
func (s *Store) ListStories(ctx context.Context, realmID int64) ([]RealmStory, error) {
	if s.pool != nil {
		rows, err := s.pool.Query(ctx, `
			SELECT id, realm_id, account_id, xuid, body, created_at
			FROM bedrock.realm_stories WHERE realm_id=$1 ORDER BY created_at DESC LIMIT 50`, realmID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []RealmStory{}
		for rows.Next() {
			var st RealmStory
			if err := rows.Scan(&st.ID, &st.RealmID, &st.AccountID, &st.XUID, &st.Body, &st.CreatedAt); err != nil {
				return nil, err
			}
			out = append(out, st)
		}
		return out, rows.Err()
	}
	s.mu.RLock()
	out := []RealmStory{}
	for _, st := range s.stories {
		if st.RealmID == realmID {
			out = append(out, st)
		}
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// AddStory inserts a Realms Story.
func (s *Store) AddStory(ctx context.Context, st RealmStory) error {
	if s.pool != nil {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO bedrock.realm_stories (id, realm_id, account_id, xuid, body, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)`, st.ID, st.RealmID, st.AccountID, st.XUID, st.Body, st.CreatedAt)
		return err
	}
	s.mu.Lock()
	s.stories[st.ID] = st
	s.mu.Unlock()
	return nil
}

// EraseAccount removes all rows owned by accountID and returns deleted gallery IDs and total row count.
func (s *Store) EraseAccount(ctx context.Context, accountID string) ([]string, int64, error) {
	var total int64
	var galleryIDs []string
	if s.pool != nil {
		rows, err := s.pool.Query(ctx, `DELETE FROM bedrock.gallery_items WHERE account_id=$1 RETURNING id`, accountID)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				galleryIDs = append(galleryIDs, id)
				total++
			}
		}
		rows.Close()
		tag, err := s.pool.Exec(ctx, `DELETE FROM bedrock.realm_stories WHERE account_id=$1`, accountID)
		if err != nil {
			return galleryIDs, total, err
		}
		total += tag.RowsAffected()
		tag, err = s.pool.Exec(ctx, `DELETE FROM bedrock.realms WHERE owner_account_id=$1`, accountID)
		if err != nil {
			return galleryIDs, total, err
		}
		total += tag.RowsAffected()
		return galleryIDs, total, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, it := range s.gallery {
		if it.AccountID == accountID {
			delete(s.gallery, id)
			galleryIDs = append(galleryIDs, id)
			total++
		}
	}
	for id, st := range s.stories {
		if st.AccountID == accountID {
			delete(s.stories, id)
			total++
		}
	}
	for id, r := range s.realms {
		if r.OwnerAccountID == accountID {
			delete(s.realms, id)
			total++
		}
	}
	return galleryIDs, total, nil
}
