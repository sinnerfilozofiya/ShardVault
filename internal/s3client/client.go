package s3client

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/shardvault/shardvault/internal/config"
)

// Client wraps AWS S3 client configured for MinIO endpoint (multipart and presign).
type Client struct {
	*s3.Client
	presign *s3.PresignClient
	cfg    *config.Config
}

// New creates an S3 client pointing at the MinIO endpoint with static credentials.
func New(ctx context.Context, cfg *config.Config) (*Client, error) {
	endpoint, err := cfg.MinIOEndpointURL()
	if err != nil {
		return nil, fmt.Errorf("endpoint: %w", err)
	}
	// MinIO path-style: http://minio:9000/bucket/key
	pathStyle := true
	region := "us-east-1"
	creds := credentials.NewStaticCredentialsProvider(cfg.MinIOAccessKey, cfg.MinIOSecretKey, "")
	opts := s3.Options{
		Region:               region,
		Credentials:          aws.NewCredentialsCache(creds),
		UsePathStyle:         pathStyle,
		BaseEndpoint:         aws.String(endpoint),
		UseARNRegion:         false,
		DisableMultiRegionAccessPoints: true,
	}
	client := s3.New(opts)
	presign := s3.NewPresignClient(client)
	return &Client{Client: client, presign: presign, cfg: cfg}, nil
}

// PresignClient returns the presign client for generating part URLs.
func (c *Client) PresignClient() *s3.PresignClient { return c.presign }
