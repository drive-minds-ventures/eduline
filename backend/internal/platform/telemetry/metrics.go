// Package telemetry exposes aggregate service metrics through a private HTTP listener.
package telemetry

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	registry       *prometheus.Registry
	requests       *prometheus.HistogramVec
	jobAttempts    *prometheus.CounterVec
	clientFailures *prometheus.CounterVec
	appRequests    *prometheus.CounterVec
}

func New(pool *pgxpool.Pool, fanoutReady func() bool) *Metrics {
	registry := prometheus.NewRegistry()
	requests := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "eduline_http_request_duration_seconds",
		Help: "Duration of HTTP requests, excluding upgraded WebSocket connections.",
	}, []string{"method", "route", "status", "area"})
	jobAttempts := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "eduline_job_attempts_total",
		Help: "Committed background job attempts by registered job kind and outcome.",
	}, []string{"kind", "outcome"})
	clientFailures := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "eduline_client_failures_total",
		Help: "Consent-gated critical client-side failures by operation and platform.",
	}, []string{"operation", "platform"})
	for _, operation := range clientOperations {
		for _, platform := range clientPlatforms {
			clientFailures.WithLabelValues(operation, platform)
		}
	}
	appRequests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "eduline_app_requests_total",
		Help: "Requests to the app API (/v1) by the app build that made them; none = the caller did not say.",
	}, []string{"platform", "version"})
	registry.MustRegister(operations{pool}, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		requests, jobAttempts, clientFailures, appRequests)
	registry.MustRegister(
		gauge("eduline_database_up", "Whether the API can ping Postgres.", func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			return boolMetric(pool.Ping(ctx) == nil)
		}),
		gauge("eduline_database_pool_acquired_connections", "Postgres connections checked out of the API pool.", func() float64 {
			return float64(pool.Stat().AcquiredConns())
		}),
		gauge("eduline_database_pool_max_connections", "Maximum number of connections in the API pool.", func() float64 {
			return float64(pool.Stat().MaxConns())
		}),
		gauge("eduline_chat_fanout_up", "Whether the chat Postgres listener is connected.", func() float64 {
			return boolMetric(fanoutReady())
		}),
	)
	return &Metrics{registry: registry, requests: requests, jobAttempts: jobAttempts, clientFailures: clientFailures, appRequests: appRequests}
}

func gauge(name, help string, read func() float64) prometheus.GaugeFunc {
	return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, read)
}

func boolMetric(ok bool) float64 {
	if ok {
		return 1
	}
	return 0
}

func (m *Metrics) ObserveHTTP(method, route, status string, elapsed time.Duration) {
	m.requests.WithLabelValues(method, route, status, routeArea(route)).Observe(elapsed.Seconds())
}

func (m *Metrics) ObserveJob(kind, outcome string) {
	m.jobAttempts.WithLabelValues(kind, outcome).Inc()
}

func (m *Metrics) ObserveClientFailure(operation, platform string) {
	m.clientFailures.WithLabelValues(operation, platform).Inc()
}

// ObserveAppRequest counts a /v1 request by app build. The caller bounds the labels (appversion.Labels).
func (m *Metrics) ObserveAppRequest(platform, version string) {
	m.appRequests.WithLabelValues(platform, version).Inc()
}

func (m *Metrics) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		MaxRequestsInFlight: 2,
		Timeout:             3 * time.Second,
	}))
	return mux
}
