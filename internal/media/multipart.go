package media

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/minio/minio-go/v7"
	"github.com/shardvault/shardvault/internal/config"
	"github.com/shardvault/shardvault/internal/repository"
	"github.com/shardvault/shardvault/internal/s3client"
)

// MultipartService handles multipart upload init, part URLs, and complete/abort using S3 API.
type MultipartService struct {
	s3c   *s3client.Client
	repo  *repository.Repository
	presigner *Presigner
	cfg   *config.Config
}

// NewMultipartService returns a MultipartService. Uses S3 client for multipart APIs and presigner for part URLs (MinIO Presign with query params).
func NewMultipartService(s3c *s3client.Client, repo *repository.Repository, presigner *Presigner, cfg *config.Config) *MultipartService {
	return &MultipartService{s3c: s3c, repo: repo, presigner: presigner, cfg: cfg}
}

// InitMultipartUpload starts a multipart upload and records it in DB. Returns uploadID and presigned URL for part 1.
func (m *MultipartService) InitMultipartUpload(ctx context.Context, bucket, key, contentType, userID string) (uploadID string, part1URL string, err error) {
	ctx, cancel := context.WithTimeout(ctx, m.cfg.MinIORequestTimeout)
	defer cancel()
	out, err := m.s3c.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      &bucket,
		Key:         &key,
		ContentType: &contentType,
	})
	if err != nil {
		return "", "", fmt.Errorf("create multipart upload: %w", err)
	}
	uploadID = *out.UploadId
	if err := m.repo.CreateMultipartUploadRecord(ctx, uploadID, bucket, key, userID); err != nil {
		_, _ = m.s3c.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &bucket, Key: &key, UploadId: &uploadID})
		return "", "", fmt.Errorf("create multipart record: %w", err)
	}
	part1URL, err = m.presigner.PresignPart(ctx, bucket, key, uploadID, 1)
	if err != nil {
		_, _ = m.s3c.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &bucket, Key: &key, UploadId: &uploadID})
		_ = m.repo.DeleteMultipartRecord(ctx, uploadID)
		return "", "", fmt.Errorf("presign part 1: %w", err)
	}
	return uploadID, part1URL, nil
}

// PresignPartURL returns a presigned URL for the given part number (for resumable uploads).
func (m *MultipartService) PresignPartURL(ctx context.Context, uploadID string, partNumber int) (bucket, key, url string, err error) {
	mup, err := m.repo.GetMultipartByUploadID(ctx, uploadID)
	if err != nil || mup == nil {
		return "", "", "", fmt.Errorf("multipart upload not found")
	}
	url, err = m.presigner.PresignPart(ctx, mup.Bucket, mup.Key, uploadID, partNumber)
	if err != nil {
		return "", "", "", err
	}
	return mup.Bucket, mup.Key, url, nil
}

// CompleteMultipartUpload completes the multipart upload and records object metadata.
func (m *MultipartService) CompleteMultipartUpload(ctx context.Context, uploadID string, parts []minio.CompletePart) (etag string, err error) {
	ctx, cancel := context.WithTimeout(ctx, m.cfg.MinIORequestTimeout)
	defer cancel()
	mup, err := m.repo.GetMultipartByUploadID(ctx, uploadID)
	if err != nil || mup == nil {
		return "", fmt.Errorf("multipart upload not found")
	}
	completed := make([]types.CompletedPart, len(parts))
	for i, p := range parts {
		pn := int32(p.PartNumber)
		et := p.ETag
		completed[i] = types.CompletedPart{PartNumber: &pn, ETag: &et}
	}
	out, err := m.s3c.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   &mup.Bucket,
		Key:      &mup.Key,
		UploadId: &uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: completed},
	})
	if err != nil {
		return "", fmt.Errorf("complete multipart: %w", err)
	}
	if err := m.repo.DeleteMultipartRecord(ctx, uploadID); err != nil {
		// log only
	}
	etagVal := ""
	if out.ETag != nil {
		etagVal = *out.ETag
	}
	uploadIDPtr := &uploadID
	_ = m.repo.InsertObject(ctx, mup.Bucket, mup.Key, "application/octet-stream", mup.UserID, 0, &etagVal, uploadIDPtr)
	return etagVal, nil
}

// AbortMultipartUpload aborts the upload and removes the DB record.
func (m *MultipartService) AbortMultipartUpload(ctx context.Context, uploadID string) error {
	ctx, cancel := context.WithTimeout(ctx, m.cfg.MinIORequestTimeout)
	defer cancel()
	mup, err := m.repo.GetMultipartByUploadID(ctx, uploadID)
	if err != nil {
		return err
	}
	if mup == nil {
		return nil
	}
	_, _ = m.s3c.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket: &mup.Bucket, Key: &mup.Key, UploadId: &uploadID,
	})
	return m.repo.DeleteMultipartRecord(ctx, uploadID)
}

// ListPartsResult is a single part info for resumable flow.
type ListPartsResult struct {
	PartNumber int
	ETag       string
	Size       int64
	LastModified time.Time
}

// ListParts returns uploaded parts for resumable flow (client can request part URLs for missing parts).
func (m *MultipartService) ListParts(ctx context.Context, uploadID string) ([]ListPartsResult, error) {
	ctx, cancel := context.WithTimeout(ctx, m.cfg.MinIORequestTimeout)
	defer cancel()
	mup, err := m.repo.GetMultipartByUploadID(ctx, uploadID)
	if err != nil || mup == nil {
		return nil, fmt.Errorf("multipart upload not found")
	}
	out, err := m.s3c.ListParts(ctx, &s3.ListPartsInput{
		Bucket: &mup.Bucket, Key: &mup.Key, UploadId: &uploadID,
	})
	if err != nil {
		return nil, fmt.Errorf("list parts: %w", err)
	}
	result := make([]ListPartsResult, 0, len(out.Parts))
	for _, p := range out.Parts {
		r := ListPartsResult{}
		if p.PartNumber != nil {
			r.PartNumber = int(*p.PartNumber)
		}
		if p.ETag != nil {
			r.ETag = *p.ETag
		}
		if p.Size != nil {
			r.Size = *p.Size
		}
		if p.LastModified != nil {
			r.LastModified = *p.LastModified
		}
		result = append(result, r)
	}
	return result, nil
}
