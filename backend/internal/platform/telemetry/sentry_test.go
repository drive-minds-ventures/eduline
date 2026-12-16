package telemetry

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
)

func TestScrubErrorKeepsOnlyStackLocations(t *testing.T) {
	const private = "sensitive-data"
	route := chi.NewRouteContext()
	route.RoutePatterns = []string{"/admin/v1/finance/payments/{id}"}
	ctx := context.WithValue(context.Background(), chi.RouteCtxKey, route)
	event := &sentry.Event{
		EventID:     "event",
		Message:     private,
		User:        sentry.User{ID: private, Email: private},
		Request:     &sentry.Request{URL: private, Data: private, Headers: map[string]string{"Authorization": private}},
		Breadcrumbs: []*sentry.Breadcrumb{{Message: private}},
		Tags:        map[string]string{"component": "bitrix.link", "private": private},
		Exception: []sentry.Exception{{
			Type:  "runtime.errorString",
			Value: private,
			Stacktrace: &sentry.Stacktrace{Frames: []sentry.Frame{{
				Filename: "handler.go", Lineno: 12, AbsPath: private, ContextLine: private,
				Vars: map[string]any{"token": private},
			}}},
		}},
	}
	data, err := json.Marshal(scrubError(event, &sentry.EventHint{Context: ctx}))
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	if strings.Contains(body, private) || strings.Contains(body, "/admin/v1/finance/") ||
		!strings.Contains(body, "handler.go") || !strings.Contains(body, `"area":"payments"`) || !strings.Contains(body, `"component":"bitrix.link"`) {
		t.Fatalf("unexpected event: %s", data)
	}
}

func TestScrubErrorKeepsStringPanicsWithoutTheirMessage(t *testing.T) {
	event := scrubError(&sentry.Event{
		Level:   sentry.LevelFatal,
		Message: "private panic value",
		Threads: []sentry.Thread{{Current: true, Stacktrace: &sentry.Stacktrace{
			Frames: []sentry.Frame{{Filename: "handler.go", ContextLine: "private source line"}},
		}}},
	}, nil)
	if event == nil || event.Message != "" || len(event.Exception) != 1 {
		t.Fatalf("expected a scrubbed panic: %+v", event)
	}
	stack := event.Exception[0].Stacktrace
	if stack == nil || len(stack.Frames) != 1 || stack.Frames[0].Filename != "handler.go" || stack.Frames[0].ContextLine != "" {
		t.Fatalf("expected a scrubbed stack: %+v", stack)
	}
}
