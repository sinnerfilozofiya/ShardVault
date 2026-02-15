package media

import (
	"context"
	"fmt"

	"github.com/minio/minio-go/v7"
	"github.com/shardvault/shardvault/internal/config"
	"github.com/shardvault/shardvault/internal/repository"
)

// DeleteService safely deletes object: soft-delete in DB and delete from MinIO.
type DeleteService struct {
	client *minio.Client
	repo   *repository.Repository
	cfg    *config.Config
}

// NewDeleteService returns a DeleteService.
func NewDeleteService(client *minio.Client, repo *repository.Repository, cfg *config.Config) *DeleteService {
	return &DeleteService{client: client, repo: repo, cfg: cfg}
}

// DeleteObject marks object as deleted in DB and removes from MinIO.
func (d *DeleteService) DeleteObject(ctx context.Context, bucket, key string) error {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.MinIORequestTimeout)
	defer cancel()
	obj, err := d.repo.GetObjectByBucketKey(ctx, bucket, key)
	if err != nil {
		return fmt.Errorf("get object: %w", err)
	}
	if obj == nil {
		return nil
	}
	if err := d.repo.SoftDelete(ctx, bucket, key); err != nil {
		return fmt.Errorf("soft delete: %w", err)
	}
	if err := d.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object: %w", err)
	}
	return nil
}
