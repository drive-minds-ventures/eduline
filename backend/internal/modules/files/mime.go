package files

import (
	"fmt"
	"mime"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxFileBytes   = 50 << 20 // 50 MiB
	MaxFolderDepth = 20
	MaxNameRunes   = 200
)

func normalizeName(raw string) (string, error) {
	s := norm.NFC.String(strings.TrimSpace(raw))
	if s == "" || s == "." || s == ".." {
		return "", fmt.Errorf("name is required")
	}
	if strings.ContainsAny(s, `/\`) {
		return "", fmt.Errorf("name cannot contain slashes")
	}
	if utf8.RuneCountInString(s) > MaxNameRunes {
		return "", fmt.Errorf("name must be at most %d characters", MaxNameRunes)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("name cannot contain control characters")
		}
	}
	return s, nil
}

// UploadInfo is a safe name for an uploaded file, the type to store it as (never one that can run in the browser) and
// how it can be previewed ("none" when it can't). head is the file's first 512 bytes.
func UploadInfo(filename string, head []byte) (name, contentType, preview string, err error) {
	name, err = normalizeName(path.Base(strings.ReplaceAll(filename, `\`, "/")))
	if err != nil {
		return "", "", "", err
	}
	sniffed := "application/octet-stream"
	if len(head) > 0 {
		sniffed = http.DetectContentType(head)
	}
	contentType, preview = resolveContentType(sniffed, name)
	return name, contentType, preview, nil
}

var blockedInlineMIME = map[string]bool{
	"text/html":              true,
	"image/svg+xml":          true,
	"application/xhtml+xml":  true,
	"text/xml":               true,
	"application/xml":        true,
	"text/javascript":        true,
	"application/javascript": true,
}

var blockedInlineExt = map[string]bool{
	".html":  true,
	".htm":   true,
	".xhtml": true,
	".svg":   true,
	".js":    true,
	".mjs":   true,
	".cjs":   true,
	".xml":   true,
}

var inlineSafeMIME = map[string]string{
	"application/pdf":  "pdf",
	"image/png":        "image",
	"image/jpeg":       "image",
	"image/gif":        "image",
	"image/webp":       "image",
	"text/plain":       "text",
	"text/csv":         "csv",
	"text/markdown":    "markdown",
	"application/json": "text",
	"video/mp4":        "video",
	"video/webm":       "video",
	"audio/mpeg":       "audio",
	"audio/wav":        "audio",
	"audio/ogg":        "audio",
}

func resolveContentType(sniffed, filename string) (storedMIME, previewKind string) {
	base, _, err := mime.ParseMediaType(sniffed)
	if err != nil || base == "" {
		base = "application/octet-stream"
	}
	base = strings.ToLower(base)
	ext := strings.ToLower(path.Ext(filename))

	if blockedInlineMIME[base] || blockedInlineExt[ext] {
		return "application/octet-stream", "none"
	}
	switch base {
	case "application/pdf":
		return "application/pdf", "pdf"
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return base, "image"
	case "video/mp4", "video/webm":
		return base, "video"
	case "audio/mpeg", "audio/wav", "audio/ogg":
		return base, "audio"
	case "application/ogg":
		if ext == ".ogg" {
			return "audio/ogg", "audio"
		}
		return "application/octet-stream", "none"
	case "text/plain":
		switch ext {
		case ".md", ".markdown":
			return "text/markdown", "markdown"
		case ".csv":
			return "text/csv", "csv"
		case ".json":
			return "application/json", "text"
		default:
			return "text/plain", "text"
		}
	case "application/zip":
		switch ext {
		case ".docx":
			return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "none"
		case ".xlsx":
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "none"
		case ".pptx":
			return "application/vnd.openxmlformats-officedocument.presentationml.presentation", "none"
		default:
			return "application/zip", "none"
		}
	default:
		return "application/octet-stream", "none"
	}
}

func previewKindFor(storedMIME string) string {
	if k, ok := inlineSafeMIME[strings.ToLower(storedMIME)]; ok {
		return k
	}
	return "none"
}

func isInlineSafe(storedMIME string) bool {
	_, ok := inlineSafeMIME[strings.ToLower(storedMIME)]
	return ok
}
