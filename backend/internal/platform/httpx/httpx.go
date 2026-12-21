// Package httpx holds the small HTTP helpers every module uses: JSON in/out, one error shape, stubs.
package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

// Error is the only error shape the API returns: {"error":{"code":"…","message":"…"}}.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	// Details are extra keys beside code and message, e.g. "missing": the fields to fill first.
	Details map[string]any `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func (e *Error) MarshalJSON() ([]byte, error) {
	out := map[string]any{"code": e.Code}
	for k, v := range e.Details {
		out[k] = v
	}
	if e.Message != "" {
		out["message"] = e.Message
	}
	return json.Marshal(out)
}

// With returns a copy of the error with an extra detail key.
func (e *Error) With(key string, v any) *Error {
	c := *e
	c.Details = map[string]any{key: v}
	for k, x := range e.Details {
		c.Details[k] = x
	}
	c.Details[key] = v
	return &c
}

func NewError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

var (
	ErrUnauthorized = NewError(http.StatusUnauthorized, "unauthorized", "")
	ErrForbidden    = NewError(http.StatusForbidden, "forbidden", "")
	ErrNotFound     = NewError(http.StatusNotFound, "not_found", "")
)

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, "bad_request", msg) }

// HandlerFunc lets handlers return an error instead of writing it themselves.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func H(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		// Our own log gets the error; Sentry (below) only a fixed description, to keep personal data out of it.
		slog.ErrorContext(r.Context(), "unhandled error", "request_id", middleware.GetReqID(r.Context()), "err", err)
		e = NewError(http.StatusInternalServerError, "internal", "")
	}
	if e.Status >= 500 && e.Status != http.StatusNotImplemented && r.URL.Path != "/readyz" && r.Context().Err() == nil {
		telemetry.CaptureError(r.Context(), "API request failed", "")
	}
	_ = JSON(w, e.Status, map[string]any{"error": e}) // the client went away: nothing to do
}

func JSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return nil
	}
	return json.NewEncoder(w).Encode(v)
}

func OK(w http.ResponseWriter, v any) error { return JSON(w, http.StatusOK, v) }

// Decode reads a JSON body (max 1 MB). The dashboard's routes reject a field they don't know; the app's don't
// (see StrictBody).
func Decode(r *http.Request, dst any) error { return decode(r, dst, StrictBody(r)) }

// DecodeStrict is Decode for the rare app route that must refuse a field it doesn't know, whoever calls it: one
// whose body is a fixed list by design (POST /v1/me/diagnostics, so nothing private can ride along). A build
// newer than the server gets a 400 there, so use it only where losing that request is harmless.
func DecodeStrict(r *http.Request, dst any) error { return decode(r, dst, true) }

// DecodeOptional is Decode for a body that may be left out: no body, an empty one or only whitespace leaves dst as
// it is. A client or proxy may send an empty body chunked (ContentLength -1), so the length can't tell.
func DecodeOptional(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return BadRequest("invalid JSON body: " + err.Error())
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return Decode(r, dst)
}

func decode(r *http.Request, dst any, strict bool) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(dst); err != nil {
		return BadRequest("invalid JSON body: " + err.Error())
	}
	return nil
}

// StrictBody: should a field the server doesn't know fail the request?
//
// Yes on the dashboard's routes (/admin/... and its sign-in, /v1/auth/staff/...): the dashboard is served by this API and deployed with it, so an
// unknown field there is a bug worth a 400. No on the app's routes: phones run builds older and newer than this
// server. After a rollback the server is older than the newest app, and a field that build sends must be ignored,
// not turn "save" into an error ("Old app versions" in AGENTS.md). Wrong types and broken JSON are a 400 everywhere.
func StrictBody(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/admin/") || strings.HasPrefix(r.URL.Path, "/v1/auth/staff/")
}

// NotImplemented marks a route that exists in the contract but has no implementation yet.
// owner = who picks it up (see docs/ARCHITECTURE.md module table).
func NotImplemented(owner string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = JSON(w, http.StatusNotImplemented, map[string]any{
			"error": Error{Code: "not_implemented", Message: "TODO(" + owner + "): " + r.Method + " " + r.URL.Path},
		})
	}
}

// Page is the common pagination query: ?limit=20&cursor=…
type Page struct {
	Limit  int
	Cursor string
}

func PageFrom(r *http.Request) Page {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return Page{Limit: limit, Cursor: r.URL.Query().Get("cursor")}
}
