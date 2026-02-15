package media

import (
	"fmt"
	"mime"
	"path"
	"strings"

	"github.com/shardvault/shardvault/internal/config"
)

// ValidateUpload checks size and content type against config. Returns nil if valid.
func ValidateUpload(cfg *config.Config, contentLength int64, contentType string) error {
	if contentLength <= 0 {
		return fmt.Errorf("content length must be positive")
	}
	if contentLength > cfg.MaxFileSize {
		return fmt.Errorf("file size %d exceeds max %d", contentLength, cfg.MaxFileSize)
	}
	return ValidateContentType(cfg, contentType)
}

// ValidateContentType checks contentType against allowed list (supports wildcards like image/*).
func ValidateContentType(cfg *config.Config, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return fmt.Errorf("invalid content type: %w", err)
	}
	for _, allowed := range cfg.AllowedMIMETypes {
		allowed = strings.TrimSpace(allowed)
		if allowed == "" {
			continue
		}
		if matchMIMEType(mediaType, allowed) {
			return nil
		}
	}
	return fmt.Errorf("content type %s not allowed", contentType)
}

func matchMIMEType(mediaType, pattern string) bool {
	if pattern == "*" || pattern == "*/*" {
		return true
	}
	if strings.HasSuffix(pattern, "/*") {
		prefix := strings.TrimSuffix(pattern, "/*")
		return mediaType == prefix || strings.HasPrefix(mediaType, prefix+"/")
	}
	return mediaType == pattern
}

// ContentTypeFromKey infers content type from object key extension if contentType is empty.
func ContentTypeFromKey(key string) string {
	ext := path.Ext(key)
	if ext == "" {
		return "application/octet-stream"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
