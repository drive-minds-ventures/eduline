package telemetry

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type OCRMetrics struct {
	duration prometheus.Histogram
	scans    *prometheus.CounterVec
	registry *prometheus.Registry
}

func NewOCR() *OCRMetrics {
	m := &OCRMetrics{
		registry: prometheus.NewRegistry(),
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "eduline_ocr_scan_duration_seconds", Help: "Elapsed storage, decoding and screening time per attempt.", Buckets: []float64{.25, .5, 1, 2, 5, 10, 20, 40, 80}}),
		scans:    prometheus.NewCounterVec(prometheus.CounterOpts{Name: "eduline_ocr_scans_total", Help: "Scan attempts with readable text or technical failure, independent of consultant approval."}, []string{"outcome"}),
	}
	for _, label := range []string{"readable", "failed"} {
		m.scans.WithLabelValues(label)
	}
	m.registry.MustRegister(m.duration, m.scans)
	// Never report host totals when the process sees a parent namespace.
	if group, err := os.ReadFile("/proc/self/cgroup"); err == nil && strings.TrimSpace(string(group)) == "0::/" {
		m.registry.MustRegister(containerUsage("/sys/fs/cgroup"))
	}
	return m
}

func (m *OCRMetrics) ObserveScan(elapsed time.Duration, readable bool) {
	outcome := "failed"
	if readable {
		outcome = "readable"
	}
	m.scans.WithLabelValues(outcome).Inc()
	m.duration.Observe(elapsed.Seconds())
}

func (m *OCRMetrics) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 1, Timeout: 3 * time.Second}))
	return mux
}

// A private cgroup v2 namespace includes Tesseract and short-lived decoder children.
type containerUsage string

var (
	cpuSeconds  = prometheus.NewDesc("eduline_ocr_container_cpu_seconds_total", "CPU seconds used by the OCR cgroup.", nil, nil)
	memoryBytes = prometheus.NewDesc("eduline_ocr_container_memory_bytes", "OCR cgroup memory.current, including cache.", nil, nil)
)

func (c containerUsage) Describe(ch chan<- *prometheus.Desc) { ch <- cpuSeconds; ch <- memoryBytes }
func (c containerUsage) Collect(ch chan<- prometheus.Metric) {
	if raw, err := os.ReadFile(filepath.Join(string(c), "memory.current")); err == nil {
		if n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil {
			ch <- prometheus.MustNewConstMetric(memoryBytes, prometheus.GaugeValue, float64(n))
		}
	}
	raw, err := os.ReadFile(filepath.Join(string(c), "cpu.stat"))
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if val, ok := strings.CutPrefix(line, "usage_usec "); ok {
			if n, err := strconv.ParseUint(val, 10, 64); err == nil {
				ch <- prometheus.MustNewConstMetric(cpuSeconds, prometheus.CounterValue, float64(n)/1e6)
			}
			return
		}
	}
}
