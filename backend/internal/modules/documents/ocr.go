package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/image/webp"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/validity"
)

type scanner struct {
	observe func(time.Duration, bool)
	db      *pgxpool.Pool
	store   storage.Store
}

func OCRQueue(pool *pgxpool.Pool, store storage.Store, observe func(time.Duration, bool)) *jobs.Queue {
	worker := scanner{db: pool, store: store, observe: observe}
	return jobs.NewOCR(pool, worker.checkUpload)
}

func (m scanner) checkUpload(ctx context.Context, payload json.RawMessage) error {
	var id, req, label, key string
	if err := json.Unmarshal(payload, &id); err != nil {
		return err
	}
	const guard = ` where id=$1 and status='uploaded' and deleted_at is null and verified_at is null and ocr_reason='pending'`
	err := m.db.QueryRow(ctx, `select requirement,label,object_key from app.student_documents`+guard, id).Scan(&req, &label, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	start := time.Now()
	scanCtx, cancel := context.WithTimeout(ctx, 80*time.Second)
	defer cancel()
	data, err := m.store.Get(scanCtx, key, MaxSize)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if m.observe != nil {
			m.observe(time.Since(start), false)
		}
		// Queue errors are logged and persisted. Keep storage URLs and keys out.
		return errors.New("OCR storage read failed")
	}
	result := screening{reason: "unreadable"}
	lines, readable := scanFile(scanCtx, data)
	if readable {
		zone, err := time.LoadLocation("Asia/Ulaanbaatar")
		if err != nil {
			return err
		}
		now := time.Now().In(zone)
		result = screen(req, label, lines, now)
		days, err := validity.BankStatementDays.Get(ctx, m.db)
		if err != nil {
			return err
		}
		result.bankStatement(req+" "+label, int(days), now)
	}
	// Leave an interrupted scan pending for the next worker.
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.observe != nil {
		m.observe(time.Since(start), readable)
	}
	return pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.student_documents set ocr_reason=$2,ocr_issued_on=$3,ocr_expires_on=$4,ocr_checked_at=now()`+guard, id, result.reason, result.issued, result.expires)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return audit.Log(ctx, tx, "", "document.ocr", "document:"+id, map[string]any{"reason": result.reason})
	})
}

type limitedOutput struct{ buf bytes.Buffer }

func (o *limitedOutput) Write(p []byte) (int, error) {
	if len(p)+o.buf.Len() > 20<<20 {
		return 0, errors.New("OCR output limit")
	}
	return o.buf.Write(p)
}

// Only fixed local commands receive file bytes. Never pass credentials or log OCR output.
func runOCR(cmd *exec.Cmd, data []byte) ([]byte, bool) {
	var out limitedOutput
	cmd.Env = []string{"OMP_THREAD_LIMIT=1", "MALLOC_ARENA_MAX=1", "LC_ALL=C"}
	if path := os.Getenv("TESSDATA_PREFIX"); path != "" {
		cmd.Env = append(cmd.Env, "TESSDATA_PREFIX="+path)
	}
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = &out
	err := cmd.Run()
	return out.buf.Bytes(), err == nil
}

// heif-convert needs paths. Use private, disposable storage and fixed filenames.
// Multi-image output is ambiguous and is left for manual review.
func decodeHEIC(ctx context.Context, data []byte) ([]byte, bool) {
	dir, err := os.MkdirTemp("", "eduline-heic-")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, false
	}
	defer root.Close()
	if err := root.WriteFile("upload.heic", data, 0600); err != nil {
		return nil, false
	}
	cmd := exec.CommandContext(ctx, "heif-convert", "upload.heic", "decoded.jpg")
	cmd.Dir = dir
	if _, ok := runOCR(cmd, nil); !ok {
		return nil, false
	}
	f, err := root.Open("decoded.jpg")
	if err != nil {
		return nil, false
	}
	defer f.Close()
	img, err := io.ReadAll(io.LimitReader(f, 20<<20+1))
	return img, err == nil && len(img) <= 20<<20
}

func scanFile(ctx context.Context, data []byte) ([]scanLine, bool) {
	pdf := bytes.HasPrefix(data, []byte("%PDF-"))
	pages := 1
	if pdf {
		info, ok := runOCR(exec.CommandContext(ctx, "pdfinfo", "-"), data)
		if !ok {
			return nil, false
		}
		pages = 0
		for line := range strings.SplitSeq(string(info), "\n") {
			if strings.HasPrefix(line, "Pages:") {
				pages, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Pages:")))
			}
		}
		if pages < 1 || pages > 20 {
			return nil, false
		}
	} else {
		if len(data) >= 12 && string(data[4:8]) == "ftyp" {
			var ok bool
			data, ok = decodeHEIC(ctx, data)
			if !ok {
				return nil, false
			}
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24000000/cfg.Height {
			return nil, false
		}
		if format == "webp" {
			img, err := webp.Decode(bytes.NewReader(data))
			if err != nil {
				return nil, false
			}
			var converted limitedOutput
			if err := jpeg.Encode(&converted, img, &jpeg.Options{Quality: 95}); err != nil {
				return nil, false
			}
			data = converted.buf.Bytes()
		}
	}
	var lines []scanLine
	for i := 1; i <= pages; i++ {
		img := data
		if pdf {
			var ok bool
			img, ok = runOCR(exec.CommandContext(ctx, "pdftoppm", "-f", strconv.Itoa(i), "-l", strconv.Itoa(i), "-singlefile", "-scale-to", "2200", "-png", "-"), data) //nolint:gosec // Fixed executable and options, page number is an integer from 1 to 20.
			if !ok {
				return nil, false
			}
		}
		tsv, ok := runOCR(exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", "eng+mon+kor", "--psm", "6", "-c", "tessedit_create_tsv=1"), img)
		if !ok {
			return nil, false
		}
		lines = append(lines, parseTSV(string(tsv))...)
	}
	return lines, len(lines) > 0
}

func parseTSV(tsv string) []scanLine {
	var lines []scanLine
	var last string
	for row := range strings.SplitSeq(tsv, "\n") {
		f := strings.SplitN(row, "\t", 12)
		if len(f) != 12 || f[0] != "5" {
			continue
		}
		word := strings.TrimSpace(f[11])
		if word == "" {
			continue
		}
		key := strings.Join(f[1:5], ":")
		if key != last {
			lines = append(lines, scanLine{})
			last = key
		}
		l := &lines[len(lines)-1]
		confidence, err := strconv.ParseFloat(f[10], 64)
		l.uncertain = l.uncertain || err != nil || confidence < 75
		l.text += " " + word
	}
	return lines
}
