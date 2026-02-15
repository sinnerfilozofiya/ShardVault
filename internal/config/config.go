package config

import (
	"crypto/tls"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds application configuration. Load from env or file; credentials from env or secret.
type Config struct {
	// MinIO / S3
	MinIOEndpoint        string
	MinIOAccessKey       string
	MinIOSecretKey       string
	MinIOBucket          string
	MinIOUseSSL          bool
	MinIOTLSSkipVerify   bool
	MinIORequestTimeout  time.Duration
	MinIOMaxRetries      int

	// PostgreSQL
	DBDSN             string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration

	// Presign TTLs
	PresignUploadTTL   time.Duration
	PresignDownloadTTL time.Duration

	// Validation
	MaxFileSize     int64
	AllowedMIMETypes []string

	// Server
	ServerAddr string
	ServerReadTimeout  time.Duration
	ServerWriteTimeout time.Duration

	// Observability
	LogLevel string
}

// Load reads configuration from the environment. Secure: use env or mounted secrets for credentials.
func Load() (*Config, error) {
	cfg := &Config{
		MinIOEndpoint:        getEnv("MINIO_ENDPOINT", "minio:9000"),
		MinIOAccessKey:       getEnv("MINIO_ACCESS_KEY", ""),
		MinIOSecretKey:       getEnv("MINIO_SECRET_KEY", ""),
		MinIOBucket:          getEnv("MINIO_BUCKET", "shardvault"),
		MinIOUseSSL:          getEnvBool("MINIO_USE_SSL", false),
		MinIOTLSSkipVerify:   getEnvBool("MINIO_TLS_SKIP_VERIFY", false),
		MinIORequestTimeout:  getEnvDuration("MINIO_REQUEST_TIMEOUT", 30*time.Second),
		MinIOMaxRetries:      getEnvInt("MINIO_MAX_RETRIES", 3),
		DBDSN:                getEnv("DATABASE_DSN", ""),
		DBMaxOpenConns:       getEnvInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:       getEnvInt("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetime:    getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
		PresignUploadTTL:     getEnvDuration("PRESIGN_UPLOAD_TTL", 15*time.Minute),
		PresignDownloadTTL:   getEnvDuration("PRESIGN_DOWNLOAD_TTL", 1*time.Hour),
		MaxFileSize:          getEnvInt64("MAX_FILE_SIZE", 100*1024*1024), // 100 MiB
		AllowedMIMETypes:     getEnvSlice("ALLOWED_MIME_TYPES", []string{"image/*", "video/*", "application/octet-stream"}),
		ServerAddr:           getEnv("SERVER_ADDR", ":8080"),
		ServerReadTimeout:    getEnvDuration("SERVER_READ_TIMEOUT", 10*time.Second),
		ServerWriteTimeout:   getEnvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
		LogLevel:             getEnv("LOG_LEVEL", "info"),
	}
	if cfg.MinIOAccessKey == "" {
		cfg.MinIOAccessKey = getEnv("MINIO_ROOT_USER", "")
	}
	if cfg.MinIOSecretKey == "" {
		cfg.MinIOSecretKey = getEnv("MINIO_ROOT_PASSWORD", "")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate checks required fields and constraints.
func (c *Config) Validate() error {
	if c.MinIOEndpoint == "" {
		return fmt.Errorf("MINIO_ENDPOINT is required")
	}
	if c.MinIOAccessKey == "" || c.MinIOSecretKey == "" {
		return fmt.Errorf("MINIO_ACCESS_KEY and MINIO_SECRET_KEY (or MINIO_ROOT_USER / MINIO_ROOT_PASSWORD) are required")
	}
	if c.MinIOBucket == "" {
		return fmt.Errorf("MINIO_BUCKET is required")
	}
	if c.DBDSN == "" {
		return fmt.Errorf("DATABASE_DSN is required")
	}
	if c.PresignUploadTTL <= 0 || c.PresignDownloadTTL <= 0 {
		return fmt.Errorf("presign TTLs must be positive")
	}
	if c.MaxFileSize <= 0 {
		return fmt.Errorf("MAX_FILE_SIZE must be positive")
	}
	return nil
}

// TLSConfig returns a TLS config for MinIO if UseSSL is true.
func (c *Config) TLSConfig() *tls.Config {
	if !c.MinIOUseSSL {
		return nil
	}
	return &tls.Config{
		InsecureSkipVerify: c.MinIOTLSSkipVerify,
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		b, _ := strconv.ParseBool(v)
		return b
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		i, _ := strconv.Atoi(v)
		return i
	}
	return def
}

func getEnvInt64(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		i, _ := strconv.ParseInt(v, 10, 64)
		return i
	}
	return def
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		d, err := time.ParseDuration(v)
		if err == nil {
			return d
		}
	}
	return def
}

func getEnvSlice(key string, def []string) []string {
	if v := os.Getenv(key); v != "" {
		return strings.Split(v, ",")
	}
	return def
}

// MinIOEndpointHostPort returns only host:port (no scheme, no path). Use this for minio-go New().
func (c *Config) MinIOEndpointHostPort() (string, error) {
	ep := strings.TrimSpace(c.MinIOEndpoint)
	if u, err := url.Parse(ep); err == nil {
		if u.Host != "" {
			ep = u.Host
		} else if u.Path != "" {
			if idx := strings.Index(u.Path, "/"); idx > 0 {
				ep = u.Path[:idx]
			} else {
				ep = u.Path
			}
		}
	}
	if idx := strings.Index(ep, "/"); idx > 0 {
		ep = ep[:idx]
	}
	if ep == "" {
		return "", fmt.Errorf("MINIO_ENDPOINT is empty or invalid")
	}
	return ep, nil
}

// MinIOEndpointURL returns scheme + host + port (no path). Use for AWS S3 client BaseEndpoint.
func (c *Config) MinIOEndpointURL() (string, error) {
	hostPort, err := c.MinIOEndpointHostPort()
	if err != nil {
		return "", err
	}
	scheme := "http"
	if c.MinIOUseSSL {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, hostPort), nil
}
