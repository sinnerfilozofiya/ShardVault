package media

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/minio/minio-go/v7"
	"github.com/shardvault/shardvault/internal/config"
	"github.com/shardvault/shardvault/internal/repository"
)

// Handlers holds dependencies for HTTP handlers.
type Handlers struct {
	cfg       *config.Config
	presigner *Presigner
	multipart *MultipartService
	deleteSvc *DeleteService
	repo      *repository.Repository
	log       *slog.Logger
}

// NewHandlers returns Handlers with all dependencies.
func NewHandlers(cfg *config.Config, presigner *Presigner, multipart *MultipartService, deleteSvc *DeleteService, repo *repository.Repository, log *slog.Logger) *Handlers {
	return &Handlers{cfg: cfg, presigner: presigner, multipart: multipart, deleteSvc: deleteSvc, repo: repo, log: log}
}

// UploadURLRequest is the JSON body for POST /upload-url.
type UploadURLRequest struct {
	Key          string `json:"key"`
	ContentType  string `json:"content_type"`
	ContentLength int64  `json:"content_length"`
	UserID       string `json:"user_id"` // or from auth middleware
}

// UploadURLResponse is the JSON response for upload URL.
type UploadURLResponse struct {
	UploadURL   string `json:"upload_url"`
	ExpiresIn   int    `json:"expires_in_seconds"`
}

// MultipartInitResponse is the response for multipart init.
type MultipartInitResponse struct {
	UploadID    string `json:"upload_id"`
	Part1URL    string `json:"part1_url"`
	ExpiresIn   int    `json:"expires_in_seconds"`
}

// PartURLRequest is the request for presigned part URL (resumable).
type PartURLRequest struct {
	UploadID   string `json:"upload_id"`
	PartNumber int    `json:"part_number"`
}

// PartURLResponse is the response for part URL.
type PartURLResponse struct {
	PartURL   string `json:"part_url"`
	ExpiresIn int    `json:"expires_in_seconds"`
}

// CompleteMultipartRequest is the request to complete multipart upload.
type CompleteMultipartRequest struct {
	UploadID string        `json:"upload_id"`
	Parts    []PartETag    `json:"parts"`
}

// PartETag is part number and ETag from UploadPart response.
type PartETag struct {
	PartNumber int    `json:"part_number"`
	ETag       string `json:"etag"`
}

// DownloadURLResponse is the response for download URL.
type DownloadURLResponse struct {
	DownloadURL string `json:"download_url"`
	ExpiresIn   int    `json:"expires_in_seconds"`
}

func (h *Handlers) UploadURL(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	var req UploadURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Key == "" || req.UserID == "" {
		http.Error(w, "key and user_id required", http.StatusBadRequest)
		return
	}
	if err := ValidateUpload(h.cfg, req.ContentLength, req.ContentType); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ct := req.ContentType
	if ct == "" {
		ct = ContentTypeFromKey(req.Key)
	}
	url, err := h.presigner.PresignUpload(ctx, h.cfg.MinIOBucket, req.Key, &PresignUploadOptions{ContentType: ct})
	if err != nil {
		h.log.Error("presign upload", "err", err, "key", req.Key)
		http.Error(w, "failed to generate upload url", http.StatusInternalServerError)
		return
	}
	// Optionally insert placeholder object (we do after client uploads; or use multipart for large)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(UploadURLResponse{
		UploadURL:   url,
		ExpiresIn:   int(h.cfg.PresignUploadTTL.Seconds()),
	})
}

func (h *Handlers) ConfirmUpload(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	var req struct {
		Key         string `json:"key"`
		UserID      string `json:"user_id"`
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"`
		ETag        string `json:"etag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Key == "" || req.UserID == "" {
		http.Error(w, "key and user_id required", http.StatusBadRequest)
		return
	}
	if err := ValidateUpload(h.cfg, req.Size, req.ContentType); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ct := req.ContentType
	if ct == "" {
		ct = ContentTypeFromKey(req.Key)
	}
	etag := &req.ETag
	if req.ETag == "" {
		etag = nil
	}
	if err := h.repo.InsertObject(ctx, h.cfg.MinIOBucket, req.Key, ct, req.UserID, req.Size, etag, nil); err != nil {
		h.log.Error("insert object", "err", err, "key", req.Key)
		http.Error(w, "failed to record upload", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) MultipartInit(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	var req struct {
		Key         string `json:"key"`
		ContentType string `json:"content_type"`
		UserID      string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Key == "" || req.UserID == "" {
		http.Error(w, "key and user_id required", http.StatusBadRequest)
		return
	}
	ct := req.ContentType
	if ct == "" {
		ct = ContentTypeFromKey(req.Key)
	}
	uploadID, part1URL, err := h.multipart.InitMultipartUpload(ctx, h.cfg.MinIOBucket, req.Key, ct, req.UserID)
	if err != nil {
		h.log.Error("multipart init", "err", err, "key", req.Key)
		http.Error(w, "failed to init multipart", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(MultipartInitResponse{
		UploadID:  uploadID,
		Part1URL:  part1URL,
		ExpiresIn: int(h.cfg.PresignUploadTTL.Seconds()),
	})
}

func (h *Handlers) PartURL(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	var req PartURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.UploadID == "" || req.PartNumber < 1 {
		http.Error(w, "upload_id and part_number required", http.StatusBadRequest)
		return
	}
	_, _, url, err := h.multipart.PresignPartURL(ctx, req.UploadID, req.PartNumber)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(PartURLResponse{
		PartURL:   url,
		ExpiresIn: int(h.cfg.PresignUploadTTL.Seconds()),
	})
}

func (h *Handlers) CompleteMultipart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	var req CompleteMultipartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.UploadID == "" || len(req.Parts) == 0 {
		http.Error(w, "upload_id and parts required", http.StatusBadRequest)
		return
	}
	parts := make([]minio.CompletePart, len(req.Parts))
	for i, p := range req.Parts {
		parts[i] = minio.CompletePart{PartNumber: p.PartNumber, ETag: p.ETag}
	}
	etag, err := h.multipart.CompleteMultipartUpload(ctx, req.UploadID, parts)
	if err != nil {
		h.log.Error("complete multipart", "err", err, "upload_id", req.UploadID)
		http.Error(w, "failed to complete upload", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"etag": etag})
}

func (h *Handlers) AbortMultipart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	uploadID := r.URL.Query().Get("upload_id")
	if uploadID == "" {
		http.Error(w, "upload_id required", http.StatusBadRequest)
		return
	}
	if err := h.multipart.AbortMultipartUpload(ctx, uploadID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DownloadURL(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerReadTimeout)
	defer cancel()
	key := r.URL.Query().Get("key")
	userID := r.URL.Query().Get("user_id")
	if key == "" {
		http.Error(w, "key required", http.StatusBadRequest)
		return
	}
	obj, err := h.repo.GetObjectByBucketKey(ctx, h.cfg.MinIOBucket, key)
	if err != nil {
		h.log.Error("get object", "err", err, "key", key)
		http.Error(w, "failed to get object", http.StatusInternalServerError)
		return
	}
	if obj == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if userID != "" && obj.UserID != userID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	url, err := h.presigner.PresignDownload(ctx, h.cfg.MinIOBucket, key)
	if err != nil {
		h.log.Error("presign download", "err", err, "key", key)
		http.Error(w, "failed to generate download url", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(DownloadURLResponse{
		DownloadURL: url,
		ExpiresIn:   int(h.cfg.PresignDownloadTTL.Seconds()),
	})
}

func (h *Handlers) Delete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.ServerWriteTimeout)
	defer cancel()
	key := r.URL.Query().Get("key")
	userID := r.URL.Query().Get("user_id")
	if key == "" {
		http.Error(w, "key required", http.StatusBadRequest)
		return
	}
	obj, err := h.repo.GetObjectByBucketKey(ctx, h.cfg.MinIOBucket, key)
	if err != nil {
		h.log.Error("get object", "err", err, "key", key)
		http.Error(w, "failed to get object", http.StatusInternalServerError)
		return
	}
	if obj == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if userID != "" && obj.UserID != userID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := h.deleteSvc.DeleteObject(ctx, h.cfg.MinIOBucket, key); err != nil {
		h.log.Error("delete object", "err", err, "key", key)
		http.Error(w, "failed to delete", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
