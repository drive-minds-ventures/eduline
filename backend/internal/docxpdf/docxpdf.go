// Package docxpdf turns a Word document into a PDF with LibreOffice, so it keeps the document's own layout.
// LibreOffice is big and isn't needed to serve the API, so it runs in its own container (cmd/topdf, the Dockerfile's
// topdf target): Handler is that service, and Client is how the API asks it (TOPDF_URL).
package docxpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const (
	maxSize     = 20 << 20
	convertTime = 40 * time.Second // the first conversion after a start sets LibreOffice up, which takes the longest
	askTime     = 60 * time.Second // the API's wait, a conversion ahead of ours included
)

// Client returns a function that asks the service at url for a PDF.
func Client(url string) func(ctx context.Context, docx []byte) ([]byte, error) {
	client := &http.Client{Timeout: askTime}
	return func(ctx context.Context, docx []byte) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(docx))
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("docxpdf: status %d", res.StatusCode)
		}
		pdf, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
		if err != nil {
			return nil, err
		}
		if len(pdf) > maxSize || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			return nil, errors.New("docxpdf: the answer isn't a PDF")
		}
		return pdf, nil
	}
}

// Handler answers POST / with the posted .docx as a PDF, one at a time, and GET /healthz. dir is scratch space:
// nothing of a document stays in it.
func Handler(soffice, dir string) http.Handler {
	turn := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /{$}", func(w http.ResponseWriter, r *http.Request) {
		docx, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSize))
		if err != nil {
			http.Error(w, "document not read", http.StatusBadRequest)
			return
		}
		select {
		case turn <- struct{}{}:
			defer func() { <-turn }()
		case <-r.Context().Done():
			return
		}
		pdf, err := convert(r.Context(), soffice, dir, docx)
		if err != nil {
			slog.ErrorContext(r.Context(), "docxpdf: not converted", "err", err)
			http.Error(w, "not converted", http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(pdf)
	})
	return mux
}

func convert(ctx context.Context, soffice, dir string, docx []byte) ([]byte, error) {
	work, err := os.MkdirTemp(dir, "doc-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work) //nolint:errcheck // Scratch space: the container's own tmpfs.
	in := filepath.Join(work, "document.docx")
	if err := os.WriteFile(in, docx, 0o600); err != nil {
		return nil, err
	}
	profile := filepath.Join(dir, "profile") // kept between conversions: making it is the slow part
	ctx, cancel := context.WithTimeout(ctx, convertTime)
	defer cancel()
	//nolint:gosec // The program is the service's own setting and the arguments are paths made here.
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+profile, "--headless", "--norestore",
		"--convert-to", "pdf:writer_pdf_Export", "--outdir", work, in)
	cmd.Env = append(os.Environ(), "HOME="+dir)
	// soffice is a script that starts the real program: stop both.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	if _, err := cmd.CombinedOutput(); err != nil {
		// A stopped LibreOffice can leave its profile locked or broken; the next conversion makes a new one.
		_ = os.RemoveAll(profile)
		return nil, fmt.Errorf("soffice: %w", errors.Join(err, ctx.Err()))
	}
	pdf, err := os.ReadFile(filepath.Join(work, "document.pdf"))
	if err != nil {
		return nil, errors.New("soffice made no PDF") // it exits 0 for a file it can't read
	}
	return pdf, nil
}
