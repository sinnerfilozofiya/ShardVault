package main

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shardvault/shardvault/internal/config"
	"github.com/shardvault/shardvault/internal/media"
	"github.com/shardvault/shardvault/internal/minioclient"
	"github.com/shardvault/shardvault/internal/repository"
	"github.com/shardvault/shardvault/internal/s3client"
)

//go:embed web
var webFS embed.FS

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		log.Error("config load", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	mc, err := minioclient.New(cfg, log)
	if err != nil {
		log.Error("minio client", "err", err)
		os.Exit(1)
	}
	if err := mc.EnsureBucket(ctx); err != nil {
		log.Error("ensure bucket", "err", err)
		os.Exit(1)
	}

	s3c, err := s3client.New(ctx, cfg)
	if err != nil {
		log.Error("s3 client", "err", err)
		os.Exit(1)
	}

	repo, err := repository.New(ctx, cfg)
	if err != nil {
		log.Error("repository", "err", err)
		os.Exit(1)
	}
	defer repo.Close()

	presigner := media.NewPresigner(mc.Client, cfg)
	multipartSvc := media.NewMultipartService(s3c, repo, presigner, cfg)
	deleteSvc := media.NewDeleteService(mc.Client, repo, cfg)
	handlers := media.NewHandlers(cfg, presigner, multipartSvc, deleteSvc, repo, log)

	mux := http.NewServeMux()
	mux.HandleFunc("/upload-url", methodHandler("POST", handlers.UploadURL))
	mux.HandleFunc("/upload/confirm", methodHandler("POST", handlers.ConfirmUpload))
	mux.HandleFunc("/multipart/init", methodHandler("POST", handlers.MultipartInit))
	mux.HandleFunc("/multipart/part-url", methodHandler("POST", handlers.PartURL))
	mux.HandleFunc("/multipart/complete", methodHandler("POST", handlers.CompleteMultipart))
	mux.HandleFunc("/multipart/abort", methodHandler("POST", handlers.AbortMultipart))
	mux.HandleFunc("/download-url", methodHandler("GET", handlers.DownloadURL))
	mux.HandleFunc("/object", methodHandler("DELETE", handlers.Delete))
	mux.HandleFunc("/health", methodHandler("GET", healthHandler(mc, repo, cfg)))

	webRoot, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	srv := &http.Server{
		Addr:         cfg.ServerAddr,
		Handler:      cors(mux),
		ReadTimeout:  cfg.ServerReadTimeout,
		WriteTimeout: cfg.ServerWriteTimeout,
	}

	go func() {
		log.Info("server listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server", "err", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "err", err)
	}
}

func cors(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func methodHandler(method string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

func healthHandler(mc *minioclient.Client, repo *repository.Repository, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := mc.Health(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("minio unhealthy"))
			return
		}
		if err := repo.Health(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("db unhealthy"))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}
}
