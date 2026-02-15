package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// InsertObject inserts object metadata. Call after successful upload or when initiating multipart.
func (r *Repository) InsertObject(ctx context.Context, bucket, key, contentType, userID string, size int64, etag, uploadID *string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO objects (bucket, key, size, content_type, user_id, etag, upload_id) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		bucket, key, size, contentType, userID, etag, uploadID)
	if err != nil {
		return fmt.Errorf("insert object: %w", err)
	}
	return nil
}

// GetObjectByBucketKey returns the active (non-deleted) object for bucket+key.
func (r *Repository) GetObjectByBucketKey(ctx context.Context, bucket, key string) (*Object, error) {
	var o Object
	err := r.pool.QueryRow(ctx,
		`SELECT id, bucket, key, size, content_type, user_id, etag, upload_id, deleted_at, created_at
		 FROM objects WHERE bucket = $1 AND key = $2 AND deleted_at IS NULL`,
		bucket, key).Scan(&o.ID, &o.Bucket, &o.Key, &o.Size, &o.ContentType, &o.UserID, &o.ETag, &o.UploadID, &o.DeletedAt, &o.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get object: %w", err)
	}
	return &o, nil
}

// SoftDelete marks the object as deleted (sets deleted_at).
func (r *Repository) SoftDelete(ctx context.Context, bucket, key string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE objects SET deleted_at = $1 WHERE bucket = $2 AND key = $3 AND deleted_at IS NULL`,
		time.Now().UTC(), bucket, key)
	if err != nil {
		return fmt.Errorf("soft delete: %w", err)
	}
	return nil
}

// UpdateObjectETag sets etag after multipart complete or single PUT.
func (r *Repository) UpdateObjectETag(ctx context.Context, bucket, key, etag string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE objects SET etag = $1 WHERE bucket = $2 AND key = $3 AND deleted_at IS NULL`,
		etag, bucket, key)
	if err != nil {
		return fmt.Errorf("update etag: %w", err)
	}
	return nil
}

// CreateMultipartUploadRecord records an in-progress multipart upload.
func (r *Repository) CreateMultipartUploadRecord(ctx context.Context, uploadID, bucket, key, userID string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO multipart_uploads (upload_id, bucket, key, user_id) VALUES ($1, $2, $3, $4)`,
		uploadID, bucket, key, userID)
	if err != nil {
		return fmt.Errorf("insert multipart: %w", err)
	}
	return nil
}

// MultipartUpload represents an in-progress multipart upload.
type MultipartUpload struct {
	UploadID  string
	Bucket    string
	Key       string
	UserID    string
	CreatedAt time.Time
}

// GetMultipartByUploadID returns multipart record for upload_id. Returns nil, nil when not found.
func (r *Repository) GetMultipartByUploadID(ctx context.Context, uploadID string) (*MultipartUpload, error) {
	var m MultipartUpload
	err := r.pool.QueryRow(ctx,
		`SELECT upload_id, bucket, key, user_id, created_at FROM multipart_uploads WHERE upload_id = $1`, uploadID).
		Scan(&m.UploadID, &m.Bucket, &m.Key, &m.UserID, &m.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get multipart: %w", err)
	}
	return &m, nil
}

// DeleteMultipartRecord removes multipart record after complete or abort.
func (r *Repository) DeleteMultipartRecord(ctx context.Context, uploadID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM multipart_uploads WHERE upload_id = $1`, uploadID)
	if err != nil {
		return fmt.Errorf("delete multipart: %w", err)
	}
	return nil
}
