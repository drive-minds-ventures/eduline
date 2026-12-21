package telemetry

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestContainerUsage(t *testing.T) {
	root := t.TempDir()
	for k, v := range map[string]string{"cpu.stat": "usage_usec 1250000\nuser_usec 100\n", "memory.current": "8192\n"} {
		if err := os.WriteFile(filepath.Join(root, k), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	reg := prometheus.NewRegistry()
	reg.MustRegister(containerUsage(root))
	families, err := reg.Gather()
	if err != nil || len(families) != 2 || families[0].Metric[0].GetCounter().GetValue() != 1.25 || families[1].Metric[0].GetGauge().GetValue() != 8192 {
		t.Fatalf("unexpected cgroup metrics %v %v", families, err)
	}
}
