package output

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/uptriva/proxmox-connector/internal/config"
	"github.com/uptriva/proxmox-connector/internal/model"
)

func TestPrometheusRender(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Unix(1700000000, 0).UTC()
	err := out.SendBatch(context.Background(), []model.Item{
		model.MetricSample{Ts: ts, Name: "pve_guest_running", Labels: map[string]string{"vmid": "100", "node": "pve1"}, Value: 1},
		model.MetricSample{Ts: ts, Name: "pve_guest_running", Labels: map[string]string{"vmid": "101", "node": "pve1"}, Value: 0},
	})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	rendered := out.render()
	if !strings.Contains(rendered, `pve_guest_running{node="pve1",vmid="100"} 1`) {
		t.Fatalf("missing first series:\n%s", rendered)
	}
	if !strings.Contains(rendered, `pve_guest_running{node="pve1",vmid="101"} 0`) {
		t.Fatalf("missing second series:\n%s", rendered)
	}
	if strings.Count(rendered, "# TYPE pve_guest_running") != 1 {
		t.Fatalf("TYPE header should appear once:\n%s", rendered)
	}
}

func TestPrometheusOverwriteSameSeries(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Now().UTC()
	sample := model.MetricSample{Ts: ts, Name: "pve_node_cpu_percent", Labels: map[string]string{"node": "pve1"}, Value: 10}
	out.SendBatch(context.Background(), []model.Item{sample})
	sample.Value = 42
	out.SendBatch(context.Background(), []model.Item{sample})
	rendered := out.render()
	if !strings.Contains(rendered, "} 42 ") {
		t.Fatalf("series should be overwritten with latest value:\n%s", rendered)
	}
	if strings.Contains(rendered, "} 10 ") {
		t.Fatalf("stale value should be gone:\n%s", rendered)
	}
}

func TestLabelEscaping(t *testing.T) {
	if got := escapeLabel(`a"b\c` + "\n"); got != `a\"b\\c\n` {
		t.Fatalf("escapeLabel broken: %q", got)
	}
}
