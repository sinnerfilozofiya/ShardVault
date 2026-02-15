package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shardvault/shardvault/internal/config"
)

// Repository provides PostgreSQL access for object metadata.
type Repository struct {
	pool *pgxpool.Pool
	cfg  *config.Config
}

// New creates a connection pool and runs migrations.
func New(ctx context.Context, cfg *config.Config) (*Repository, error) {
	pool, err := pgxpool.New(ctx, cfg.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("pgxpool new: %w", err)
	}
	pool.Config().MaxConns = int32(cfg.DBMaxOpenConns)
	pool.Config().MinConns = int32(cfg.DBMaxIdleConns)
	pool.Config().MaxConnLifetime = cfg.DBConnMaxLifetime
	r := &Repository{pool: pool, cfg: cfg}
	if err := r.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return r, nil
}

func (r *Repository) migrate(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS objects (
			id BIGSERIAL PRIMARY KEY,
			bucket TEXT NOT NULL,
			key TEXT NOT NULL,
			size BIGINT NOT NULL,
			content_type TEXT NOT NULL,
			user_id TEXT NOT NULL,
			etag TEXT,
			upload_id TEXT,
			deleted_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE UNIQUE INDEX IF NOT EXISTS idx_objects_bucket_key_active ON objects(bucket, key) WHERE deleted_at IS NULL;
		CREATE INDEX IF NOT EXISTS idx_objects_user_id ON objects(user_id);
		CREATE INDEX IF NOT EXISTS idx_objects_deleted_at ON objects(deleted_at) WHERE deleted_at IS NULL;

		CREATE TABLE IF NOT EXISTS multipart_uploads (
			id BIGSERIAL PRIMARY KEY,
			upload_id TEXT NOT NULL UNIQUE,
			bucket TEXT NOT NULL,
			key TEXT NOT NULL,
			user_id TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_multipart_uploads_upload_id ON multipart_uploads(upload_id);
	`)
	return err
}

// Close closes the pool.
func (r *Repository) Close() {
	r.pool.Close()
}

// Health checks DB connectivity.
func (r *Repository) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return r.pool.Ping(ctx)
}

// DB returns the underlying pool for raw queries if needed (e.g. transactions).
func (r *Repository) DB() *pgxpool.Pool { return r.pool }

// Object metadata as stored in DB.
type Object struct {
	ID          int64
	Bucket      string
	Key         string
	Size        int64
	ContentType string
	UserID      string
	ETag        *string
	UploadID    *string
	DeletedAt   *time.Time
	CreatedAt   time.Time
}
