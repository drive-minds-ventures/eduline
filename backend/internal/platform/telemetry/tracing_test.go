package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRequestTraceUsesRouteTemplateAndLinksDependencies(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	oldTracer := requestTracer
	requestTracer = provider.Tracer("test")
	t.Cleanup(func() {
		requestTracer = oldTracer
		_ = provider.Shutdown(context.Background())
	})

	for _, path := range []string{"/healthz", "/readyz", "/admin/assets/index.js"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if _, span := StartRequest(r); span != nil {
			t.Errorf("excluded path %s was traced", path)
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/documents/private-id?token=secret", strings.NewReader("private body"))
	request.Header.Set("Authorization", "Bearer private-token")
	request.Header.Set("Traceparent", "00-11111111111111111111111111111111-1111111111111111-01")
	request, span := StartRequest(request)
	_, dependency := StartDependency(request.Context(), "PostgreSQL query")
	EndDependency(dependency, true)
	EndRequest(span, "POST", "/v1/documents/{id}", http.StatusInternalServerError)

	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want two", len(spans))
	}
	child, root := spans[0], spans[1]
	if child.Parent().SpanID() != root.SpanContext().SpanID() ||
		child.Parent().TraceID() != root.SpanContext().TraceID() || root.Parent().IsValid() {
		t.Fatal("dependency must be linked to a new API trace")
	}
	if child.Name() != "PostgreSQL query" || len(child.Attributes()) != 0 || child.Status().Code != codes.Error {
		t.Fatal("unexpected query detail in span")
	}
	if root.Name() != "POST /v1/documents/{id}" || root.Status().Code != codes.Error {
		t.Fatal("request span must use the route template and show server errors")
	}
	if len(root.Attributes()) != 4 {
		t.Fatal("request span has attributes outside the explicit allowlist")
	}
	for _, attr := range root.Attributes() {
		if strings.Contains(attr.Value.String(), "private") || strings.Contains(attr.Value.String(), "secret") {
			t.Fatal("private request information reached a span")
		}
	}
}
