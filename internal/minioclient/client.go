package minioclient

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/shardvault/shardvault/internal/config"
)

// Client wraps MinIO client and provides health check.
type Client struct {
	*minio.Client
	cfg *config.Config
	log *slog.Logger
}

// New creates a MinIO client from config. Uses credentials from config (env or secret).
// minio-go expects endpoint as host:port only (no scheme/path); TLS is set via opts.Secure.
func New(cfg *config.Config, log *slog.Logger) (*Client, error) {
	endpoint, err := cfg.MinIOEndpointHostPort()
	if err != nil {
		return nil, fmt.Errorf("minio endpoint: %w", err)
	}
	opts := &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
		Secure: cfg.MinIOUseSSL,
		Region: "us-east-1",
	}
	mc, err := minio.New(endpoint, opts)
	if err != nil {
		return nil, fmt.Errorf("minio new: %w", err)
	}
	return &Client{Client: mc, cfg: cfg, log: log}, nil
}

// Health pings MinIO (bucket exists or list buckets). Uses context timeout from config.
func (c *Client) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.MinIORequestTimeout)
	defer cancel()
	_, err := c.Client.BucketExists(ctx, c.cfg.MinIOBucket)
	if err != nil {
		return fmt.Errorf("minio health: %w", err)
	}
	return nil
}

// EnsureBucket creates the bucket if it does not exist.
func (c *Client) EnsureBucket(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.MinIORequestTimeout)
	defer cancel()
	ok, err := c.Client.BucketExists(ctx, c.cfg.MinIOBucket)
	if err != nil {
		return fmt.Errorf("bucket exists: %w", err)
	}
	if ok {
		return nil
	}
	err = c.Client.MakeBucket(ctx, c.cfg.MinIOBucket, minio.MakeBucketOptions{})
	if err != nil {
		return fmt.Errorf("make bucket: %w", err)
	}
	c.log.Info("minio bucket created", "bucket", c.cfg.MinIOBucket)
	return nil
}
