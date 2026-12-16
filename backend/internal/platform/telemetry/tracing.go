package telemetry

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/time/rate"
)

var requestTracer trace.Tracer

// InitTracing configures an optional, bounded exporter. It runs before the API accepts traffic.
func InitTracing(environment string) (func(), error) {
	rawEndpoint := os.Getenv("TRACE_OTLP_ENDPOINT")
	noop := func() {}
	if rawEndpoint == "" {
		return noop, nil
	}
	endpoint, err := url.Parse(rawEndpoint)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" ||
		endpoint.Fragment != "" || !strings.HasSuffix(endpoint.Path, "/v1/traces") ||
		(endpoint.Scheme != "https" && !(environment == "dev" && endpoint.Scheme == "http")) {
		return noop, errors.New("invalid trace endpoint")
	}

	sampleRatio := 0.05
	if raw := os.Getenv("TRACE_SAMPLE_RATE"); raw != "" {
		sampleRatio, err = strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(sampleRatio) || sampleRatio < 0 || sampleRatio > 1 {
			return noop, errors.New("invalid trace sampling ratio")
		}
	}
	if sampleRatio == 0 {
		return noop, nil
	}

	instanceID, token := os.Getenv("TRACE_OTLP_INSTANCE_ID"), os.Getenv("TRACE_OTLP_TOKEN")
	if (instanceID == "") != (token == "") || (environment == "prod" && token == "") {
		return noop, errors.New("incomplete trace credentials")
	}
	headers := map[string]string{}
	if token != "" {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(instanceID+":"+token))
	}
	exporter, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(endpoint.String()),
		otlptracehttp.WithHTTPClient(&http.Client{
			Timeout: 4 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
		otlptracehttp.WithHeaders(headers),
		otlptracehttp.WithCompression(otlptracehttp.GzipCompression),
		otlptracehttp.WithTimeout(4*time.Second),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	if err != nil {
		return noop, err
	}

	if environment == "prod" {
		environment = "production"
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", "eduline-api"),
			attribute.String("deployment.environment.name", environment),
		)),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(sampleRatio))),
		sdktrace.WithBatcher(exporter,
			sdktrace.WithMaxQueueSize(512),
			sdktrace.WithMaxExportBatchSize(128),
			sdktrace.WithExportTimeout(5*time.Second),
		),
	)
	report := rate.Sometimes{Interval: time.Minute}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {
		report.Do(func() { slog.Warn("Trace export failed") })
	}))
	requestTracer = provider.Tracer("eduline/api")
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			slog.Warn("Trace exporter shutdown timed out")
		}
	}, nil
}

func StartRequest(r *http.Request) (*http.Request, trace.Span) {
	if requestTracer == nil || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		(!strings.HasPrefix(r.URL.Path, "/v1/") && !strings.HasPrefix(r.URL.Path, "/admin/v1/")) {
		return r, nil
	}
	// Public callers cannot raise the sampling rate or attach arbitrary propagation data.
	ctx, span := requestTracer.Start(r.Context(), "API request",
		trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindServer))
	return r.WithContext(ctx), span
}

func EndRequest(span trace.Span, method, route string, status int) {
	if span == nil {
		return
	}
	if span.IsRecording() {
		span.SetName(method + " " + route)
		span.SetAttributes(
			attribute.String("http.request.method", method),
			attribute.String("http.route", route),
			attribute.Int("http.response.status_code", status),
			attribute.String("eduline.area", routeArea(route)),
		)
	}
	EndDependency(span, status >= 500)
}

// StartDependency records only known operation names below an already sampled request.
func StartDependency(ctx context.Context, operation string) (context.Context, trace.Span) {
	parent := trace.SpanFromContext(ctx)
	if !parent.SpanContext().IsSampled() {
		return ctx, nil
	}
	return parent.TracerProvider().Tracer("eduline/dependencies").Start(ctx, operation, trace.WithSpanKind(trace.SpanKindClient))
}

func EndDependency(span trace.Span, failed bool) {
	if span == nil {
		return
	}
	if failed {
		span.SetStatus(codes.Error, "")
	}
	span.End()
}
