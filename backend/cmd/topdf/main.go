// Command topdf turns Word documents into PDFs for the API (internal/docxpdf). It has no database, storage or keys.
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

	"github.com/drive-minds-ventures/eduline/backend/internal/docxpdf"
)

func main() {
	// The image has no wget: its health check asks the running service this way.
	if len(os.Args) > 1 && os.Args[1] == "-check" {
		if err := check(); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("topdf stopped", "error", err)
		os.Exit(1)
	}
}

func addr() string {
	if a := os.Getenv("ADDR"); a != "" {
		return a
	}
	return ":8070"
}

func check() error {
	_, port, err := net.SplitHostPort(addr())
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr(), Handler: docxpdf.Handler(soffice, os.TempDir()), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(stopCtx)
	}()
	slog.Info("topdf started", "addr", addr())
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
