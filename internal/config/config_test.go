package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValidConfig(t *testing.T) {
	path := writeTempConfig(t, `
proxmox:
  url: pve.example.com:8006
  api_token: "monitoring@pve!uptriva=secret"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Proxmox.URL != "https://pve.example.com:8006" {
		t.Fatalf("expected https scheme upgrade, got %q", cfg.Proxmox.URL)
	}
	if cfg.Proxmox.TimeoutSeconds != 15 {
		t.Fatalf("expected default timeout 15, got %d", cfg.Proxmox.TimeoutSeconds)
	}
	if cfg.Collect.Metrics.IntervalSeconds != 60 {
		t.Fatalf("expected default metrics interval 60, got %d", cfg.Collect.Metrics.IntervalSeconds)
	}
}

func TestLoadRejectsMissingURL(t *testing.T) {
	path := writeTempConfig(t, `
proxmox:
  api_token: "monitoring@pve!uptriva=secret"
`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for missing url")
	}
}

func TestLoadRejectsMalformedToken(t *testing.T) {
	path := writeTempConfig(t, `
proxmox:
  url: https://pve.example.com:8006
  api_token: "not-a-token"
`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for malformed token")
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("PVE_TEST_TOKEN", "monitoring@pve!uptriva=expanded")
	path := writeTempConfig(t, `
proxmox:
  url: https://pve.example.com:8006
  api_token: "$PVE_TEST_TOKEN"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Proxmox.APIToken != "monitoring@pve!uptriva=expanded" {
		t.Fatalf("env expansion failed: %q", cfg.Proxmox.APIToken)
	}
}

func TestTrailingSlashStripped(t *testing.T) {
	path := writeTempConfig(t, `
proxmox:
  url: "https://pve.example.com:8006/"
  api_token: "monitoring@pve!uptriva=secret"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Proxmox.URL != "https://pve.example.com:8006" {
		t.Fatalf("trailing slash not stripped: %q", cfg.Proxmox.URL)
	}
}
