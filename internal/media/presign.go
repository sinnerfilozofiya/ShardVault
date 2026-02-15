package media

import (
	"context"
	"fmt"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/shardvault/shardvault/internal/config"
)

// Presigner generates presigned upload and download URLs.
type Presigner struct {
	client *minio.Client
	cfg    *config.Config
}

// NewPresigner returns a Presigner using the given MinIO client and config.
func NewPresigner(client *minio.Client, cfg *config.Config) *Presigner {
	return &Presigner{client: client, cfg: cfg}
}

// PresignDownload returns a presigned GET URL for the object, valid for cfg.PresignDownloadTTL.
func (p *Presigner) PresignDownload(ctx context.Context, bucket, key string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, p.cfg.MinIORequestTimeout)
	defer cancel()
	u, err := p.client.Presign(ctx, "GET", bucket, key, p.cfg.PresignDownloadTTL, nil)
	if err != nil {
		return "", fmt.Errorf("presign get: %w", err)
	}
	return u.String(), nil
}

// PresignUploadOptions restrict the presigned PUT (e.g. content-type).
type PresignUploadOptions struct {
	ContentType   string
	ContentLength int64
}

// PresignUpload returns a presigned PUT URL. Options can set Content-Type (sent as query/header in presign).
func (p *Presigner) PresignUpload(ctx context.Context, bucket, key string, opts *PresignUploadOptions) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, p.cfg.MinIORequestTimeout)
	defer cancel()
	var reqParams url.Values
	if opts != nil && opts.ContentType != "" {
		reqParams = url.Values{"Content-Type": {opts.ContentType}}
	}
	u, err := p.client.Presign(ctx, "PUT", bucket, key, p.cfg.PresignUploadTTL, reqParams)
	if err != nil {
		return "", fmt.Errorf("presign put: %w", err)
	}
	return u.String(), nil
}

// PresignPart returns a presigned URL for uploading one part of a multipart upload.
func (p *Presigner) PresignPart(ctx context.Context, bucket, key, uploadID string, partNumber int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, p.cfg.MinIORequestTimeout)
	defer cancel()
	reqParams := url.Values{
		"uploadId":   {uploadID},
		"partNumber": {fmt.Sprintf("%d", partNumber)},
	}
	u, err := p.client.Presign(ctx, "PUT", bucket, key, p.cfg.PresignUploadTTL, reqParams)
	if err != nil {
		return "", fmt.Errorf("presign part: %w", err)
	}
	return u.String(), nil
}
