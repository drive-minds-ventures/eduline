// Command ocr processes one document at a time. It never starts the API or runs migrations.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("OCR startup failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	s := config.LoadStorage()
	url := os.Getenv("DATABASE_URL")
	if url == "" || s.S3Endpoint == "" || s.S3AccessKey == "" || s.S3SecretKey == "" {
		return errors.New("DATABASE_URL, S3_ENDPOINT, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	for _, tool := range []string{"tesseract", "pdfinfo", "pdftoppm", "heif-convert"} {
		if _, err := exec.LookPath(tool); err != nil {
			return err
		}
	}
	store, err := storage.New(storage.Options{Endpoint: s.S3Endpoint, Region: s.S3Region, Bucket: s.S3Bucket, AccessKey: s.S3AccessKey, SecretKey: s.S3SecretKey, UseSSL: s.S3UseSSL, ExistingBucketOnly: true})
	if err != nil {
		return errors.New("invalid OCR storage configuration")
	}
	if store, err = storage.NewSealed(store, s.FileKey, ""); err != nil {
		return err
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	cfg.MinConns = 0
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return errors.New("cannot open OCR database pool")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return errors.New("cannot connect to OCR database")
	}
	metrics := telemetry.NewOCR()
	if addr := os.Getenv("METRICS_ADDR"); addr != "" {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		srv := &http.Server{Handler: metrics.Handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
		defer srv.Close() //nolint:errcheck // Private scrape listener closes on worker shutdown.
		go func() {
			if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("OCR metrics stopped", "error", err)
			}
		}()
	}
	slog.Info("OCR worker started", "concurrency", 1)
	documents.OCRQueue(pool, store, metrics.ObserveScan).Run(ctx, 1)
	return nil
}
